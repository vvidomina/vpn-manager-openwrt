# Task 184 — Reject Ambiguous Audit JSON Records

## Finding and root cause

Go's `encoding/json` silently accepts duplicate object keys and keeps the last
value. `parseAuditRecord()` decoded the top-level audit object into a map, so
duplicate keys could make a record ambiguous. `tx_id: null` was also silently
treated as absent.

## Verified `tx_id` contract and source

The normative contract in `analysis/13` §8.2 lists `tx_id` as part of the audit
record and describes it as optional. It does not explicitly permit JSON `null`.
Therefore `tx_id`, when present, must be a JSON string; `null`, numbers,
booleans, arrays and objects are rejected.

## Implementation summary

- `internal/audit/audit.go`: added `checkDuplicateTopLevelKeys()`, which uses a
  streaming JSON decoder to detect duplicate top-level keys before map decoding.
  Duplicate required and optional keys are rejected regardless of order or
  value equality.
- `tx_id` handling now rejects JSON `null` and other non-string values.
- Existing required-field, type, semantic and sequence validation is unchanged.

## Regression tests and results

Added focused tests for duplicate required keys, duplicate `tx_id`, unchanged
active/rotated files, and rejected `tx_id` values (`null`, number, boolean,
array, object). Retained existing Task 182 and 183 tests.

Verification:
- `go test -count=1 ./internal/audit ./internal/devices ./internal/api ./internal/ubus` — PASS.
- `go test -race -count=1 ./internal/audit ./internal/devices` in WSL2 — PASS.
- `go vet ./...` — PASS.
- `gofmt -l` on changed Go files — no files listed.
- `git diff --check` — PASS.

## Files changed

- `internal/audit/audit.go`
- `internal/audit/audit_test.go`
- `analysis/13-stage2-data-models.md`
- `analysis/00-README.md`
- `analysis/184-audit-json-ambiguity-report.md`

## Remaining limitations or accepted risks

- Only top-level duplicate keys are checked, as the audit record contract has no
  nested objects.
- Host-level task only; no target-router verification is claimed.
