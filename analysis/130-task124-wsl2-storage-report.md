# Task 130 — WSL2-Native Overnight Test Result Storage

## 1. Root cause and changes

The runner's default evidence directory was the Windows path
`D:\VPN-Manager-Test-Results\`, converted to `/mnt/d/...`. The runner also
silently redirected output to `~/vpmon-test-results` or `/tmp/vpmon-test-results`
when storage failed. Both behaviors are wrong for the WSL2 execution
environment and can hide storage failures.

Changes:
- Default output directory is now `Path.home() / "VPN-Manager-Test-Results"`,
  resolved from the current WSL2 Linux user's home directory.
- No Windows-mounted path is used as the default.
- `ensure_storage()` no longer falls back to another directory. It returns a
  clear error for the requested destination and lets the caller stop.
- `_command_run()` stops before router probes or the long-running test when
  storage validation fails.
- Task 129 protections remain: atomic timestamped directories, collision-safe
  creation, non-empty `--no-timestamp` refusal, and preservation of prior
  evidence on packaging/scan failure.
- README and CLI help were updated for the WSL2-native default.

## 2. Exact default path resolution behavior

- `DEFAULT_BASE_DIR = str(Path.home() / "VPN-Manager-Test-Results")`.
- Explicit `--out` paths are still supported.
- Explicit Windows paths are still converted by `windows_to_wsl()` when supplied.
- The WSL2-native default contains no `/mnt/` prefix and no hardcoded username.

## 3. Storage failure and no-fallback behavior

- `ensure_storage()` creates the requested directory and verifies that it is
  writable.
- On failure it returns `(requested_path, error_message)` and does not create or
  use an alternative directory.
- `_command_run()` prints the error and returns exit code 3 before any router
  probe or long-running execution.
- Previously collected evidence is not deleted or overwritten.

## 4. Tests added and results

- Updated `test_default_base_dir` to assert the home-based default.
- Replaced the fallback test with a no-fallback test.
- Added a public CLI test proving storage failure returns before probes.
- Task 129 regression tests remain present and passing.

## 5. WSL2 environment and Python version

- WSL2 Ubuntu 24.04.5 LTS
- Python 3.12.3 (`/usr/bin/python3`)
- Git 2.43.0

## 6. Compile and diff-check results

- `sh tools/overnight/test.sh`: exit code 0, 124 tests, 0 failures.
- `python3 -m py_compile tools/overnight/vpmon/*.py tools/overnight/tests/*.py`:
  exit code 0.
- `git diff --check` on changed task files: exit code 0.

## 7. Commit hash and push status

- Commit hash: `2ef932ceb524c6e48b262254ae967976a6f9db46`
- Push status: pushed to `origin/work` by normal fast-forward after verification.

## 8. Remaining limitations

- Host-side verification only. No target-router or long-duration test was run.
- Host-side PASS does not establish target-router or long-duration stability.
- The 10-hour test requires a separate owner decision after independent review.
