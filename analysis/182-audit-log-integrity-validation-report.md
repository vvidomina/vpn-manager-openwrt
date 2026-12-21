# Task 182 — Enforce Full Audit Log Integrity Validation

## 1. Root cause

`Append()` in `internal/audit/audit.go` read the active audit journal, but validated
only its last non-empty JSONL record before assigning the next sequence number.
An earlier corrupted or inconsistent record could therefore remain in the journal
while a new record was appended. Rotation also happened before the last-record
validation in the limit path.

## 2. Changed files and behavior

- `internal/audit/audit.go`
  - Added `validateEntry()`, which checks sequence, timestamp, actor, source,
    object, field and result against the existing audit contract.
  - `Append()` now validates every non-empty record in `audit.jsonl` before
    append or rotation.
  - Sequence numbers must be positive and strictly increasing.
  - Invalid or inconsistent journals return `VM_ERR_STORAGE` before any write.
  - Empty-file behavior is unchanged.
  - Publication-outcome handling in `write()` is unchanged.
- `internal/audit/audit_test.go`
  - Added regression tests for corrupted first, middle and final records,
    invalid JSON, missing or invalid required fields, duplicate and decreasing
    sequences, valid strictly increasing journals, empty journals and corruption
    at the rotation boundary.
- `analysis/13-stage2-data-models.md`
  - Documented the full-journal validation requirement in §8.2.
- `analysis/00-README.md`
  - Added index row 182.

## 3. Tests executed and exact results

- `go test -count=1 ./internal/audit` — PASS (`ok`, 1.164s).
- `go test -race -count=1 ./internal/audit ./internal/devices` — PASS (see §5).
- `go test -count=1 ./internal/audit ./internal/devices ./internal/api ./internal/ubus` — PASS (see §5).
- `go vet ./...` — PASS (see §5).
- `gofmt -l internal/audit/audit.go internal/audit/audit_test.go` — no files listed.
- `git diff --check` — PASS (no whitespace errors).

## 4. Remaining limitations

- This task is host-level. No target-router verification was performed and none
  is claimed.
- The validation is intentionally limited to the existing audit entry model and
  contract; it does not introduce a new journal format or storage subsystem.
- Existing residual risks from Phase 5 remain unchanged and are not reclassified
  as PASS.

## 5. Independent audit findings

Independent review of the final diff found no Critical or Major finding. The
implementation validates before every append and rotation path, rejects invalid
and inconsistent journals without modifying active or rotated files, preserves
sequence handling and publication-outcome semantics, and remains compatible
with existing audit entries and rotation.
