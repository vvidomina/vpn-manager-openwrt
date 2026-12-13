# Task 128 — Task 124 Corrections Report

## 1. Summary

- Verdict: **PASS** (host-side).
- Both Task 127 failures are fixed.
- Regression tests were added for both defects.
- The complete host test suite passes in WSL2 with Python 3.12: 115 tests, 0 failures.
- Static checks pass.
- No router operations were performed. No long-duration test was disturbed.

## 2. Initial repository state and base commit

- Branch: `work`
- Base commit: `278341885e97fc14951b89023fe1d064acf733d9` (Task 124)
- Working tree before changes: clean, except the preserved untracked file `task77-documentation-corrections.patch` and the untracked Task 127 report `analysis/127-task124-wsl2-host-verification-report.md`.
- The Task 124 commit and the Task 127 report were present.

## 3. Root causes

### Defect A — negative duration parsing

- Location: `tools/overnight/vpmon/duration.py`, `parse_duration`.
- Symptom: `parse_duration("-5")` returned `5` instead of raising.
- Root cause: the compound-parsing branch used `re.findall(r"(\d+(?:\.\d+)?)\s*([a-z]*)", text)`, which silently dropped the leading minus sign and treated `-5` as `5` seconds. The negative sign was never inspected.

### Defect B — CLI preflight and harness validation ordering

- Location: `tools/overnight/vpmon/cli.py`, `_command_run`.
- Symptom: `test_skip_preflight_does_not_bypass_harness_checks` expected return code `3` but got `2`.
- Root cause: duration validation ran first in `_command_run`. In non-interactive mode without `--duration`, the function printed `vpmon: --duration is required in non-interactive mode` and returned `2` before the mandatory harness identity check in `_preflight` could run. This allowed a missing duration error to mask the harness safety check.

## 4. Changes made

- `tools/overnight/vpmon/duration.py`
  - Added a check that rejects any input containing `-` before preset/compound parsing.
  - Negative values now raise `DurationError` (a subclass of `ValueError`).
  - Valid positive formats are unchanged.

- `tools/overnight/vpmon/cli.py`
  - Reordered `_command_run` so that storage handling, timestamped run-directory creation, initial config build, and the mandatory harness identity check (`_preflight`) run before duration validation and interactive confirmation.
  - Duration validation and confirmation now occur only after harness safety checks pass.
  - A preflight failure still returns `3`; a missing duration in non-interactive mode still returns `2`, but only after harness checks have passed.
  - Exit-code semantics and the `--skip-preflight` distinction (ordinary preflight vs. mandatory harness validation) are preserved.

- `tools/overnight/tests/test_duration.py`
  - Added `test_negative_rejected` covering negative strings and numbers.

- `tools/overnight/tests/test_harness.py`
  - Added `test_missing_duration_returns_two_after_preflight`: preflight passes, then missing duration returns `2`.
  - Added `test_skip_preflight_skips_preflight_in_vpnmand_mode`: vpnmand mode with `--skip-preflight` does not call `_preflight` and returns `2` on missing duration.

- `analysis/127-task124-wsl2-host-verification-report.md`
  - Carried forward as verification evidence (no content change).

## 5. WSL2 environment

- Distribution: Ubuntu 24.04.5 LTS (Noble Numbat)
- Python: `/usr/bin/python3`, version 3.12.3
- Git: 2.43.0
- Repository path: `/home/user/work/vpn-manager-openwrt`

No installation or upgrade was performed.

## 6. Commands and results

Focused tests during development:

```
python3 -m py_compile tools/overnight/vpmon/*.py tools/overnight/tests/*.py
```

Result: success (`PY_COMPILE_OK`).

```
python3 -m unittest tests.test_duration tests.test_harness -v
```

Result: 31 tests, OK.

Complete host test suite:

```
sh tools/overnight/test.sh
```

- Exit code: `0`
- Tests run: 115
- Failures: 0
- Errors: 0
- Duration: 21.320 s

Static checks:

```
git diff --check
```

Result: clean (exit code 0).

Python compilation (WSL2):

```
python3 -m py_compile tools/overnight/vpmon/*.py tools/overnight/tests/*.py
```

Result: success.

## 7. Remaining limitations or unverified behaviour

- Host-side verification only. No router or long-duration validation was performed.
- `--no-timestamp` behaviour and confirmation/`--yes` behaviour still have no dedicated tests (unchanged from Task 127).
- Incremental evidence preservation is verified only through the event recorder tests.

## 8. Final verdict

Verdict: **PASS** (host-side).

All acceptance criteria for Task 128 are met: both failures fixed, regression tests added, complete suite passes, static checks pass, no unrelated changes, no router operations, protected patch preserved. Task 124 remains awaiting owner acceptance and merge approval.