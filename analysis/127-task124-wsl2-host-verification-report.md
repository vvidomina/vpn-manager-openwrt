# Task 127 — Task 124 WSL2 Host Verification Report

## 1. Summary

- Verdict: **FAIL**.
- Verification was performed in the required WSL2 Ubuntu 24.04 environment with Python 3.12.3.
- The complete host test suite ran 112 tests and reported 2 failures.
- Static checks (Python compilation and `git diff --check`) passed.
- No implementation, test, README or normative document was changed by this task. No router or owner-run test was touched.

## 2. Repository state

- Windows repository path: `C:\Users\user\.config\freebuff-desktop\local-projects\5ff852a1-bd68-4c16-aaa9-537bcd63a909`
- WSL2 repository path: `/home/user/work/vpn-manager-openwrt`
- Branch: `work`
- HEAD: `278341885e97fc14951b89023fe1d064acf733d9`
- Expected Task 124 commit: `278341885e97fc14951b89023fe1d064acf733d9`
- Match: yes (local HEAD equals expected commit and `origin/work`).
- Working tree: clean. No staged or unstaged changes.
- Untracked file preserved: `task77-documentation-corrections.patch` (Windows side, untouched).
- Synchronization performed: `git fetch origin` then `git checkout -b work origin/work`. The previous WSL state was a clean detached HEAD at `4f97c676b4cb680b204b534ea6da8334b1f998e0`; it is an ancestor of `origin/work`, so the update was a safe fast-forward. No reset, clean, rebase or force operation was used.

## 3. WSL2 environment

- Distribution: Ubuntu 24.04.5 LTS (Noble Numbat)
- Kernel: `6.18.58.1-microsoft-standard-WSL2` (x86_64)
- Python executable: `/usr/bin/python3`
- Python version: `3.12.3`
- Git version: `2.43.0`
- WSL version: 3.0.5 (WSLg 1.0.79, MSRDC 1.2.7391, Direct3D 1.611.1-81528511, DXCore 10.0.26100.1-240331-1435.ge-release)
- Repository path inside WSL2: `/home/user/work/vpn-manager-openwrt`
- Current working directory at test time: `/home/user/work/vpn-manager-openwrt`

Python 3.12 was available. No installation or upgrade was performed.

## 4. Host test suite

Command (run from the repository root inside WSL2):

```
sh tools/overnight/test.sh
```

Underlying command executed by the script:

```
python3 -m unittest discover -s tools/overnight/tests -t tools/overnight -v
```

- Exit code: `1`
- Tests run: 112
- Failures: 2
- Errors: 0
- Duration: 21.301 s

Full failure 1:

```
FAIL: test_invalid_rejected (tests.test_duration.DurationParseTests.test_invalid_rejected)
Traceback (most recent call last):
  File "/home/user/work/vpn-manager-openwrt/tools/overnight/tests/test_duration.py", line 37, in test_invalid_rejected
    with self.assertRaises((DurationError, ValueError)):
AssertionError: (<class 'vpmon.duration.DurationError'>, <class 'ValueError'>) not raised
```

Reproduction of the cause (read-only check):

```
parse_duration("-5") -> 5   (no exception)
```

The negative sign is ignored, so `-5` is parsed as 5 seconds instead of being rejected.

Full failure 2:

```
FAIL: test_skip_preflight_does_not_bypass_harness_checks (tests.test_harness.VpnmandCompatibilityTest.test_skip_preflight_does_not_bypass_harness_checks)
Traceback (most recent call last):
  File "/home/user/work/vpn-manager-openwrt/tools/overnight/tests/test_harness.py", line 326, in test_skip_preflight_does_not_bypass_harness_checks
    self.assertEqual(code, 3)
AssertionError: 2 != 3
```

Cause: the test invokes `run` with `--skip-preflight` and `--process-mode harness` but supplies no `--duration`. In non-interactive mode `_command_run` prints `vpmon: --duration is required in non-interactive mode` and returns `2` before reaching the preflight path, so the mocked preflight (which is expected to fail with return code `3`) is never called. The test expects return code `3`.

All other 110 tests passed, including the Task 124 duration, storage and runner tests.

## 5. Task 124-specific coverage matrix

| # | Required behaviour | Corresponding test(s) | Result | Notes |
|---|---|---|---|---|
| 1 | Duration parsing and validation | `tests.test_duration.DurationParseTests.test_presets`, `test_custom_seconds`, `test_compound`, `test_invalid_rejected`, `test_format` | Partial (FAIL) | `test_invalid_rejected` failed for input `-5` (see section 4). |
| 2 | Supported presets and 10-hour default | `test_presets`, `test_presets_contains_all_required`, `test_default_duration_is_ten_hours` | PASS | Default is 36000 s (10 h). |
| 3 | Custom duration handling | `test_custom_seconds`, `test_compound` | PASS | Seconds, floats, compound forms. |
| 4 | Runner stopping at the selected duration | `tests.test_duration_runner.DurationRunnerTests.test_duration_stops_run` | PASS | `stopped_by == "duration_elapsed"`. |
| 5 | Timestamped run directories | `tests.test_storage.StorageTests.test_create_timestamped_dir_separate`, `test_create_timestamped_dir_never_overwrites` | PASS | Distinct directories; existing directory is not overwritten. |
| 6 | `--no-timestamp` behaviour | None found | Not covered | No dedicated test for the `--no-timestamp` branch in `cli.py`. |
| 7 | Windows path conversion | `tests.test_storage.StorageTests.test_windows_path_conversion` | PASS | `D:\foo\bar` -> `/mnt/d/foo/bar`; POSIX paths unchanged. |
| 8 | Storage failure and fallback | `tests.test_storage.StorageTests.test_ensure_storage_failure_fallback`, `test_ensure_storage_ok` | PASS | Unwritable path falls back to a writable local directory and reports an error. |
| 9 | Incremental evidence preservation | `tests.test_events.RecorderTest.test_append_only_and_sequence`, `test_reopen_appends` | PASS (indirect) | Event recorder is append-only and reopens in append mode. No direct test that the runner writes evidence incrementally during a run. |
| 10 | Ctrl+C and interrupted-run finalization | `tests.test_runner.RunnerTest.test_stop_before_loop_still_finalizes` | PASS | `request_stop("sigint")` before the loop still produces a final snapshot and a `run_finished` event. |
| 11 | Confirmation and `--yes` behaviour | None found | Not covered | No dedicated test for the interactive confirmation or `--yes` path in `cli.py`. |
| 12 | Prevention of overwriting existing results | `tests.test_storage.StorageTests.test_create_timestamped_dir_never_overwrites` | PASS | A pre-existing timestamped directory keeps its contents; a new directory is created. |

Coverage note: items 6 and 11 have no dedicated tests. A test name alone is not proof; for items with tests, the assertions were inspected and found to cover the stated behaviour, except where noted.

## 6. Static checks

- Python compilation of all Task 124 modules and tests:
  - Command: `python3 -m py_compile tools/overnight/vpmon/*.py tools/overnight/tests/*.py`
  - Result: success (`PY_COMPILE_OK`).
- Whitespace check on the Task 124 commit:
  - Command: `git diff --check 2783418^ 2783418`
  - Result: clean (exit code 0).
- Scope review of the Task 124 commit (`2783418^..2783418`):
  - Changed files are limited to `tools/overnight/` and `analysis/124-configurable-long-running-vpn-tunnel-test-report.md`.
  - No product code, router code, or unrelated files were changed.

## 7. Failures, limitations and unverified behaviour

- Two test failures (section 4) prevent a PASS verdict.
- `--no-timestamp` behaviour and confirmation/`--yes` behaviour have no dedicated tests, so they are not runtime-verified here. They were checked by source review only.
- Incremental evidence preservation is verified only through the event recorder tests, not through an end-to-end runner run.
- Runtime verification on an actual router was not performed. No router connection was made and no owner-run test was disturbed.
- The duration parsing defect for negative input (`-5`) is a real implementation defect, not an environment issue.

## 8. Final verdict

Verdict: **FAIL**.

Reasons:
- The host test suite did not fully pass (112 tests, 2 failures).
- Python 3.12 was available and the environment was correct, so the failures are not environment blockers.
- Static checks passed.

Smallest required follow-up:
1. Fix `parse_duration` in `tools/overnight/vpmon/duration.py` so that a leading minus sign is rejected (for example, require the numeric regex to reject `-5`, or validate `seconds > 0` after parsing negative values).
2. Fix either the test or the implementation for `test_skip_preflight_does_not_bypass_harness_checks` so that the duration is available in non-interactive mode (or the test supplies `--duration`), allowing the mocked preflight failure to be reached and return code 3.
3. Add dedicated tests for `--no-timestamp` and confirmation/`--yes` behaviour if coverage is required.

Task 124 remains awaiting owner acceptance. No commit or push was performed by this task.