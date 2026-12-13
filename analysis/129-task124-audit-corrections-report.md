# Task 129 — Close Task 124 Audit Findings: CLI Validation and Evidence Storage Safety

## 1. Initial repository state

- Branch: `work`
- Base commit: `206ae599ceb5d6b0b319ff99de26dc45796f24a8`
- Working tree: clean apart from preserved untracked `task77-documentation-corrections.patch`
- Remote: `origin/work` at the same commit; no divergence

## 2. Environment

- WSL2 Ubuntu 24.04.5 LTS
- Python 3.12.3 (`/usr/bin/python3`)
- Git 2.43.0
- Existing project dependencies only; no installation or upgrade performed

## 3. Root cause and correction per finding

### Finding 1 — Major: duration validation precedes mandatory harness checks

Root cause: `main()` called `_config_from_args(args)` before opening the router
session and before `_command_run()`. `_config_from_args()` parsed `--duration` and
raised `OptionError` on malformed or negative input, so exit code 2 could be
returned before mandatory harness identity checks ran. Task 128 fixed only the
missing-duration branch inside `_command_run()`.

Correction:
- `_config_from_args()` no longer parses or validates `--duration`; it sets
  `Config.duration = 0.0`. Duration parsing stays in `_command_run()`, after
  storage handling, run-directory creation, initial config build and mandatory
  `_preflight()` (including harness identity).
- Mandatory harness identity/ownership checks therefore run before duration
  validation, confirmation or other ordinary argument errors.
- `--skip-preflight` still runs `_preflight()` in harness mode, so it cannot
  bypass mandatory harness checks.
- vpnmand behavior and documented exit codes are unchanged.

### Finding 2 — Major: `--no-timestamp` can overwrite or mix existing evidence

Root cause: `--no-timestamp` selected the base output directory directly and
created it with `exist_ok=True`, allowing a new run to overwrite, append to or
mix with existing reports, events, CSV data and package markers.

Correction:
- `_command_run()` now refuses to start when the selected `--no-timestamp`
  directory is non-empty. The refusal happens before any existing file is
  changed and returns exit code 3.
- Timestamped runs continue to use a unique directory.
- `finalize_package()` no longer deletes a stale `evidence.tar.gz` or
  `PACKAGE-READY.json` when a scan fails. Previously completed evidence is
  preserved; only `SANITIZATION-FAILED.json` is written.
- Incremental evidence collection within the current run is preserved.

### Finding 3 — Minor: timestamped directory creation race

Root cause: `create_timestamped_dir()` checked `candidate.exists()` and then
called `mkdir(exist_ok=True)`, which is not an atomic uniqueness guarantee.

Correction:
- Directory creation now uses `mkdir(exist_ok=False)` and retries with the next
  suffix on `FileExistsError`. Concurrent or colliding creation attempts never
  return the same directory and never modify an existing directory.

### Finding 4 — Minor: unreachable duplicate finalization code

Root cause: `_command_run()` contained a second, unreachable finalization block
after the terminal `return`.

Correction:
- The duplicate block was removed. The active finalization path still handles
  success, failure and interruption.

### Finding 5 — Minor: harness-mode README example

Root cause: manual test instructions did not consistently show the explicit
harness-mode options for a complete run.

Correction:
- Added a complete, copyable WSL2 harness-mode example to
  `tools/overnight/README.md`, including all required harness paths and
  `--process-mode harness`, and stated that the harness must already be running
  and that the runner never starts or stops it.

## 4. Files changed and reasons

- `tools/overnight/vpmon/cli.py`: deferred duration validation; added
  non-empty-directory refusal for `--no-timestamp`; removed unreachable
  duplicate finalization.
- `tools/overnight/vpmon/storage.py`: atomic timestamped directory creation.
- `tools/overnight/vpmon/package.py`: preserve existing evidence on scan failure.
- `tools/overnight/README.md`: complete harness-mode example.
- `tools/overnight/tests/test_harness.py`: public `main()` precedence and
  storage-refusal regression tests.
- `tools/overnight/tests/test_storage.py`: atomic collision regression test.
- `tools/overnight/tests/test_runner.py`: updated sanitization gate assertion to
  reflect preservation of prior evidence.

## 5. Regression tests and coverage

- Public CLI path tests cover:
  1. harness mode + invalid negative duration + invalid/missing harness identity:
     mandatory harness failure takes precedence.
  2. harness mode + invalid negative duration + valid harness identity:
     duration error is returned.
  3. harness mode + missing duration + invalid harness identity:
     mandatory harness failure takes precedence.
  4. harness mode + missing duration + valid harness identity:
     expected duration/usage error.
  5. `--skip-preflight` does not bypass mandatory harness identity checks.
  6. vpnmand mode retains documented behavior.
  7. `--no-timestamp` refuses a non-empty directory and preserves existing files.
- Storage tests cover atomic collision-safe timestamped directory creation.
- Packaging tests cover preservation of prior evidence on scan failure.

## 6. Exact commands and exit codes

1. `sh tools/overnight/test.sh`
   - Exit code: 0
   - Result: 123 tests, 0 failures, 0 errors
2. `python3 -m py_compile vpmon/*.py tests/*.py`
   - Exit code: 0
3. `git diff --check` on changed files
   - Exit code: 0
4. Focused public-path and storage tests are included in the full suite above.

## 7. Full test-suite result

- 123 tests run, 0 failures, 0 errors.
- Duration: 21.439 s.

## 8. Static-check results

- Python compilation: PASS (exit code 0).
- `git diff --check` for changed task files: PASS (exit code 0).
- Note: the repository-wide `git diff --check` reports pre-existing trailing
  whitespace in `analysis/23-test-plan.md`, which is unrelated to this task and
  was not modified.

## 9. Evidence-preservation test results

- Refused run: an existing marker file in a non-empty `--no-timestamp`
  directory remained unchanged and the run returned exit code 3.
- Packaging/scan failure: an existing archive and `PACKAGE-READY.json` remained
  present after a failed scan; `SANITIZATION-FAILED.json` was written.

## 10. Remaining limitations

- Host-side verification only. No target-router, long-duration or SSH/router
  operations were performed.
- Host-side PASS does not establish target-router or long-duration stability.
- Task 124 and Task 128 remain awaiting owner acceptance and merge approval.

## 11. Final verdict

PASS (host-side).
