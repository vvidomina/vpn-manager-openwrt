# Task 185 — Audit Journal Parser Integrity and Validation

## 1. Original problem

Tasks 182–184 strengthened validation, but `parseAuditRecord()` still decoded the
original JSON into `Entry` after validating a map. Go's case-insensitive struct
field matching could let a case-variant key override the validated value. Unknown
fields were also not rejected.

## 2. Field-validation matrix

| JSON field | Go field | Required | JSON type | Semantic validation | Empty permitted |
|---|---|---|---|---|---|
| `seq` | `Seq` | yes | integer | positive; strictly increasing in journal | no |
| `ts` | `TS` | yes | string | valid RFC3339; non-empty | no |
| `actor` | `Actor` | yes | string | non-empty | no |
| `source` | `Source` | yes | string | one of `luci`, `import`, `automatic`, `recovery`, `api` | no |
| `object` | `Object` | yes | string | non-empty | no |
| `field` | `Field` | yes | string | non-empty | no |
| `old` | `Old` | yes | string | none | yes |
| `new` | `New` | yes | string | none | yes |
| `result` | `Result` | yes | string | non-empty | no |
| `undoable` | `Undoable` | yes | boolean | none | `false` permitted |
| `tx_id` | `TxID` | no | string | none | yes |

Compatibility: existing valid records remain accepted. `tx_id` is absent or a
JSON string. `null` is not accepted for `tx_id`.

## 3. Selected decoding strategy

The parser now uses one authoritative path:

1. Check the top-level JSON object and reject duplicate keys.
2. Decode the object into a map.
3. Reject unknown fields and case variants through an exact allowlist.
4. Validate presence and JSON types.
5. Decode each field into an explicit local value.
6. Construct `Entry` only from those validated values.
7. Run semantic validation on that `Entry`.

The original JSON is no longer decoded into `Entry`.

## 4. Exact key matching and duplicate-key policy

- JSON object keys are case-sensitive.
- Only the documented lowercase field names are accepted.
- Exact duplicate keys are rejected.
- Case variants such as `SEQ`, `SOURCE` and `TX_ID` are rejected as unknown
  fields.
- Unknown fields are rejected.
- No Go struct field alias can influence decoding because the final `Entry` is
  constructed explicitly.

## 5. Type and semantic validation rules

- `seq` must be a JSON integer, not a decimal, string, boolean, array or object.
- String fields must be JSON strings.
- `undoable` must be a JSON boolean.
- `tx_id`, if present, must be a JSON string.
- Required fields cannot be absent or `null`.
- Semantic checks from Tasks 182–184 are retained: positive sequence, strict
  increase, RFC3339 timestamp, allowed source and non-empty required fields.

## 6. Append/rotation safety analysis

Validation runs on every existing active record before append or rotation. A
rejected record returns `VM_ERR_STORAGE` and changes neither `audit.jsonl` nor
`audit.jsonl.1`. Rotation cannot occur before validation completes.

## 7. Regression test matrix and results

Added or retained tests for:

- JSON object structure: root array/scalar, empty object, truncated object,
  malformed JSON, two adjacent objects, trailing garbage, nested scalar value.
- Field names: exact duplicates, duplicate identical values, case variants,
  Go field aliases, unknown fields.
- Required fields: absent, `null`, correct and incorrect types.
- Types: integer, decimal, string, boolean, null, array and object for `seq`;
  strings, `undoable` and `tx_id`.
- Semantics: positive, duplicate and decreasing sequences; RFC3339 timestamp;
  allowed and invalid source; empty strings and `undoable: false`.
- File preservation: byte-for-byte checks for active and rotated files.
- Valid compatibility: optional `tx_id`, empty `old`/`new`, appended record and
  sequence progression.

Verification results:
- `go test -count=1 ./internal/audit ./internal/devices ./internal/api ./internal/ubus` — PASS.
- `go test -race -count=1 ./internal/audit ./internal/devices` in WSL2 — PASS.
- `go vet ./...` — PASS.
- `gofmt -l` on changed Go files — no files listed.
- `git diff --check` — PASS.

## 8. Answers to the ten review questions

1. Yes. Each field has one validated value and one explicit construction path.
2. No. Duplicate or case-variant keys are rejected before construction.
3. No. Unknown keys are rejected by the exact allowlist.
4. No. Required `null` values are rejected.
5. No. Wrong JSON types are rejected before zero values can be used.
6. No. Semantic validation uses the constructed `Entry`.
7. No. Validation failures return before any write.
8. No. Rotation follows complete validation.
9. Yes. Accepted values match the documented contract.
10. Yes. Errors do not include journal contents or sensitive values.

## 9. Files changed

- `internal/audit/audit.go`
- `internal/audit/audit_test.go`
- `analysis/13-stage2-data-models.md`
- `analysis/00-README.md`
- `analysis/185-audit-journal-parser-integrity-report.md`

## 10. Remaining limitations and accepted risks

- Only top-level duplicate keys are checked, matching the flat audit schema.
- Host-level task only; no target-router verification is claimed.
- No new audit format, daemon, dependency or Storage redesign was introduced.
