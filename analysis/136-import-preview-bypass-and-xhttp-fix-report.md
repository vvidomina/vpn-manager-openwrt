# Task 136 — Import preview bypass and XHTTP ambiguity fix

**Date:** 2026-12-14
**Branch:** `work`
**Base:** `531f5519dad062dfd75363d216248b4e6d37324f` (Task 134)
**Scope:** Git publication only after a focused fix; no router work, no merge.

---

## 1. Findings and root causes

### Finding 1 — Major: Xray JSON through URL/file bypassed preview

`Manager.addLocked()` rejected only a non-empty `Source.JSON` field. It then
fetched and parsed URL/file content. A URL or file that returned an Xray
outbound, outbound array or full Xray configuration therefore reached
`persistParsedLocked()` without `preview` and `confirm`.

Root cause: the direct JSON guard checked the request field, not the fetched
content. The parser already classifies accepted JSON in `ImportMeta.Format`, but
`add` did not use that result before persistence.

### Finding 2 — Minor: conflicting XHTTP aliases

`parseJSONStream()` selected `xhttpSettings` first and fell back to
`splithttpSettings`. When both were present, one was silently discarded.

Root cause: precedence-based selection had no conflict check.

---

## 2. Implementation

### Direct add rejection by fetched content

`internal/subscriptions/manager.go`:

- Added the stable error helper `errJSONRequiresPreview()`:
  `VM_ERR_INVALID_ARGUMENT: subscriptions.add: Xray JSON must be imported through preview and confirmation`.
- Direct `Source.JSON` still uses the same helper.
- After `ParseImport()`, `addLocked()` rejects a result whose `ImportMeta.Format`
  starts with `xray-json`.
- The check runs before `buildReportWithMeta()` and before any persistence or
  assignment reconciliation. No product file is written.
- Ordinary URI subscription content keeps the existing add path.

`internal/subscriptions/json_import.go`:

- A JSON array is reported as `xray-json-array` only when at least one element
  has a `protocol` field, so an arbitrary JSON array such as `[1,2,3]` is not
  misclassified as an Xray outbound array. It keeps the existing validation
  result: no usable servers.
- Single outbound documents keep `xray-json-outbound`; full configurations keep
  `xray-json-config`.

This reuses the existing parser and classification. No second parser, import
job, staging store or network listener was added.

### XHTTP conflict

`internal/subscriptions/json_import.go` now rejects an outbound containing both
`xhttpSettings` and `splithttpSettings` with:

`xhttpSettings and splithttpSettings cannot be combined`

Each alias remains supported on its own and maps to the same typed XHTTP fields.

---

## 3. Documentation changes

- `analysis/12-stage2-ubus-api.md` — documents fetched JSON rejection, the exact
  stable error and the fact that no product file is written first.
- `analysis/13-stage2-data-models.md` — preview staging applies to pasted, URL
  and file JSON.
- `analysis/17-requirements-matrix.md` — REQ-175 now covers URL/file JSON and
  unchanged settings/assignments on rejection.
- `analysis/22-scope-v1.md` — simultaneous XHTTP aliases are in the explicit
  rejection list.
- This report.

No approved product decision was changed.

---

## 4. Regression tests

Added `internal/subscriptions/add_json_test.go`:

- `TestAddRejectsXrayJSONFromURLAndFile` — six cases:
  - URL single outbound, URL outbound array, URL full configuration.
  - File single outbound, file outbound array, file full configuration.
  - Asserts the exact stable error and `VM_ERR_INVALID_ARGUMENT`.
  - Asserts `servers.json`, `subscriptions.json` and `settings.json` are
    byte-for-byte unchanged, including the absent-file state.
  - Asserts the assignment reconciliation hook runs zero times.
  - Asserts the subscription list remains empty.
- `TestAddAcceptsNormalURISubscriptionFromURLAndFile` — normal VLESS URL and
  Trojan file feeds still import.
- `TestPreviewURLConfirmsStagedContentWithoutRedownload` — previews a URL JSON
  document, changes the server response, then confirms; the persisted host is
  the staged host, not the changed response.
- `TestAddRejectsMalformedJSONWithExistingError` — malformed JSON keeps its
  parse error and is not classified as a preview requirement.
- `TestAddDoesNotClassifyArbitraryJSONAsXrayJSON` — `[1,2,3]` returns a
  validation error, not the preview error.

Added to `internal/subscriptions/json_import_test.go`:

- `TestParseJSONXHTTPSettingsAliases` — `xhttpSettings` alone and
  `splithttpSettings` alone preserve path, Host and `packet-up` mode in the
  typed model.
- `TestParseJSONRejectsConflictingXHTTPAliases` — both fields present produces
  one rejected entry with `cannot be combined`.

The existing compiler test `TestBuildNewTransports` checks that the typed XHTTP
fields produce `streamSettings.xhttpSettings` with the expected mode.

---

## 5. Verification

Run in Linux/WSL2, Go 1.27.4.

| Command | Result |
|---|---|
| `go test ./...` | Pass for all packages; `cmd/vpmtestctl` has no test files |
| `go test -race ./internal/subscriptions ./internal/api ./internal/xray` | Pass |
| `go vet ./...` | Pass |
| `gofmt -l internal` | Empty |
| `git diff --check` | Clean |

Focused tests were run first:

```text
go test ./internal/subscriptions
ok github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions
```

No target test, router access or production configuration change was made.

---

## 6. Independent review

A fresh review of the complete diff found:

| Severity | Finding | Result |
|---|---|---|
| Major | URL/file JSON could bypass preview | Fixed; six URL/file regression cases including all three document shapes |
| Minor | Both XHTTP aliases were silently resolved | Fixed; conflict rejected, both individual forms tested |
| Minor | An arbitrary JSON array could be labelled as Xray JSON | Fixed by requiring at least one object with a `protocol` field; regression test added |
| — | No secrets added to the new errors, reports or tests | Confirmed |

No Critical or Major finding remains known.

This is a separate review pass by the implementation agent, not an external
independent audit.

---

## 7. Commit and publication

The Task 136 changes are committed in one focused commit on `work`. The commit
SHA is the `work` HEAD at publication; the final response records it and
`origin/work` is verified to point to it.

`main` was not modified, merged into or pushed. The protected untracked files
`.wsl_tmp_config` and `task77-documentation-corrections.patch` were not changed.

---

## 8. Remaining limitations

- The URL/file rejection is applied to `subscriptions.add`. A later subscription
  `update` keeps its existing semantics: a valid non-empty feed replaces the set
  as a subscription refresh, under the existing update contract, not as a manual
  preview-confirmed import. This task did not change auto-update behavior.
- No real router or Hysteria2 traffic test was performed. That is outside this
  task.
- Windows-only `cmd/vpnmand` kernel `flock` tests remain platform-limited;
  Linux/WSL2 is the Go test evidence for this task.
