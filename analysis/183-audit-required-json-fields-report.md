# Task 183 — Validate Required Audit JSON Fields

## Finding

Task 182 validated semantic fields, but `json.Unmarshal()` into `Entry` accepts
omitted required fields and JSON `null` by leaving Go zero values. In particular,
`old`, `new` and `undoable` could pass validation when missing or null.

## Changes

- `internal/audit/audit.go`: added `parseAuditRecord()`, which validates the
  JSON object structure and required JSON types before decoding into `Entry`.
  Required fields are `seq` integer, `ts`, `actor`, `source`, `object`,
  `field`, `old`, `new` and `result` strings, and `undoable` boolean. `tx_id`
  remains optional. Missing keys, JSON `null` and incorrect types return
  `VM_ERR_STORAGE`.
- `internal/audit/audit_test.go`: added focused tests for missing, null and
  wrong-type `old`, `new` and `undoable`, valid empty strings and
  `undoable: false`, optional `tx_id`, and unchanged active/rotated files.
- `analysis/13-stage2-data-models.md`: clarified required JSON types and
  optional `tx_id`.

## Tests executed

- `go test -count=1 ./internal/audit` — PASS.
- Required host checks are run in the verification step below.

## Remaining limitations

- Host-level task only; no target-router verification is claimed.
- The check uses the existing audit entry model and does not change the audit
  format, rotation, or publication-outcome behavior.
