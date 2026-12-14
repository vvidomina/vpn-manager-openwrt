# Task 137 — Confirmed Xray JSON imports are static

**Date:** 2026-12-14
**Branch:** `work`
**Base:** `f62ede066450ce421eefeb83cd3cff63a5394eb6` (Task 136)
**Final decision:** **PASS** for the implementation and host-test scope. No router
or target test was performed.

---

## 1. Finding and root cause

The Task 136 review found one remaining Major issue: a confirmed Xray JSON import
from a URL or file kept its original source in `subscriptions.json`.

Root cause: `Manager.Confirm()` passed the staged `Source` to
`persistParsedLocked()`. That function stored `src.URL` and `src.File` without
looking at `ImportMeta.Format`. A later `subscriptions.update` therefore fetched
the same URL or file again. Changed JSON content could replace the confirmed
server set without a new preview and confirmation.

Pasted JSON had no URL or file, so it was already static. URL and file JSON were
not.

---

## 2. Implementation

`internal/subscriptions/json_import.go`:

- Added `isXrayJSONFormat()` as the single check for the parser formats
  `xray-json-outbound`, `xray-json-array` and `xray-json-config`.

`internal/subscriptions/manager.go`:

- `addLocked()` now uses the same helper.
- `persistParsedLocked()` is the confirmation/persistence boundary. When the
  parsed format is Xray JSON, it replaces the source with an empty `Source`
  before building the stored subscription.
- The change covers pasted, URL and file previews with one rule.
- Ordinary URI subscription sources are not touched.
- No raw JSON is stored: the stored subscription has no URL/file and the raw
  document is not part of the model.
- No new source type, scheduler, staging store or update path was added.

The existing preview staging is unchanged: SID binding, 5-minute TTL, one-shot
consumption, partial-import confirmation and exact staged content are retained.

`subscriptions.update` already returns
`VM_ERR_VALIDATION: subscriptions.update: a manual Xray JSON import has no update source`
when both stored source fields are empty. With the source cleared, it returns
that error before any fetch or write.

---

## 3. Tests

Added `internal/subscriptions/static_import_test.go`:

- `TestConfirmedURLJSONIsStatic`
  - Preview a URL JSON document; change the URL response; confirm.
  - The imported server is the staged server.
  - The stored subscription has no URL and no file.
  - `update` returns the no-source validation error.
  - The HTTP source is fetched only once.
  - `subscriptions.json`, `servers.json` and `settings.json` are byte-for-byte
    unchanged after the failed update.
  - The assignment reconciliation hook does not run.
  - The API server view and report contain no UUID, `outbounds` or `vnext`.
- `TestConfirmedFileJSONIsStatic`
  - Preview a file array; change the file; confirm.
  - The imported server is the staged array entry.
  - The stored subscription has no file.
  - The source file is deleted; `update` still returns the no-source error and
    cannot reread it.
  - Persisted product files remain unchanged.
- `TestConfirmedPastedJSONIsStatic`
  - Pasted JSON confirms with no URL/file and cannot be updated.
- `TestURIURLAndFileSubscriptionsKeepUpdateSources`
  - URI URL and URI file imports keep their sources.
  - Both update successfully from the changed source.
- Existing preview tests still cover foreign SID, reuse, expiry, restart and
  one-shot confirmation.

Focused result:

```text
go test ./internal/subscriptions
ok github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions
```

---

## 4. Documentation

- `analysis/17-requirements-matrix.md` — REQ-175 now requires confirmed Xray
  JSON imports from pasted input, URL or file to be static, with no update
  source or raw JSON; ordinary URI subscriptions keep their source.
- `analysis/12-stage2-ubus-api.md` — `confirm` drops the URL/file source; `update`
  returns the documented validation error without fetching.
- `analysis/13-stage2-data-models.md` — `subscriptions.json` stores the typed set
  and report only for a confirmed JSON import.
- This report.

No approved decision or unrelated requirement was changed.

---

## 5. Verification

Linux/WSL2, Go 1.27.4.

| Command | Result |
|---|---|
| `go test ./...` | Pass for all packages; `cmd/vpmtestctl` has no test files |
| `go test -race ./internal/subscriptions ./internal/api ./internal/xray` | Pass |
| `go vet ./...` | Pass |
| `gofmt -l internal` | Empty |
| `git diff --check` | Clean |

No target, router, network or production configuration operation was performed.

---

## 6. Independent review

A fresh review of the final diff checked:

| Check | Result |
|---|---|
| Confirmed JSON from URL cannot keep `url` | Fixed and tested |
| Confirmed JSON from file cannot keep `file` | Fixed and tested |
| Pasted JSON stays static | Tested |
| No raw JSON in persistent files | Tested by content checks |
| `update` cannot fetch a static JSON source | Fetch counter and deleted-file test |
| Failed update leaves servers/subscriptions/settings unchanged | Byte comparison |
| URI URL/file subscriptions still update | Tested |
| Preview SID/TTL/one-shot/partial semantics unchanged | No code change in staging; existing tests pass |
| Secrets in API view or report | Tested |
| Unrelated files changed | None |

No Critical or Major finding remains known.

This is a separate review pass by the implementation agent, not an external
independent audit.

---

## 7. Commit and publication

The Task 137 changes are committed in one focused commit on `work`. The commit
SHA is the `work` HEAD at publication; the final task response records it and
verifies that `origin/work` points to it.

`main` was not modified, merged into or pushed. The protected untracked files
`.wsl_tmp_config` and `task77-documentation-corrections.patch` were not changed.

---

## 8. Remaining limitations

- No router or AX3000T test was performed. It is outside this task.
- Windows-only `cmd/vpnmand` kernel `flock` tests remain platform-limited;
  Linux/WSL2 is the Go test evidence.
- The subscription update remains a synchronous manager call in tests and the
  existing asynchronous operation wrapper in the API. This task changed neither.
