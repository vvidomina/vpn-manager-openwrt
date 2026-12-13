# Task 132 — Reproducible Overnight Harness Preparation

## 1. Source files and reports inspected

- `tools/overnight/vpmon/harness.py`
- `tools/overnight/vpmon/cli.py`
- `cmd/vpmtestctl/main.go`
- `analysis/119-real-tunnel-validation-report.md`
- `analysis/122-overnight-harness-integration-report.md`
- `analysis/123-overnight-harness-target-validation-report.md`
- `analysis/130-task124-wsl2-storage-report.md`
- `analysis/131-task130-documentation-consistency-report.md`
- `tools/overnight/README.md`

## 2. Exact verified preparation workflow

The README now documents the existing, source-verified procedure:

1. Install and verify the Test Build; confirm `vpnmand` is running and Xray is stopped.
2. Create a dedicated temporary directory.
3. Obtain the applied configuration through `vpnmanager.enable` and `vpnmanager.disable`,
   then copy `/etc/vpnmanager/xray/config.json` to the temporary test configuration.
4. Add one loopback SOCKS inbound and change `fallbackTag` to `blackhole`.
5. Validate with `/usr/bin/xray run -test`.
6. Create the runtime directory.
7. Start `vpmtestctl serve` with all required flags.
8. Open the SSH local forward.
9. Run `vpmon` in harness mode.
10. Stop only the `vpmtestctl` parent process.
11. Remove the dedicated temporary directory and verify cleanup.

## 3. Commands and paths checked against source

- Harness flags and required options were checked against `newProcFlags` and
  `validate()` in `cmd/vpmtestctl/main.go`.
- Harness identity requirements were checked against `verify()` in
  `tools/overnight/vpmon/harness.py`.
- Runner options and the storage default were checked against `tools/overnight/vpmon/cli.py`.
- The test configuration steps reuse the verified Task 119 procedure.

## 4. Documentation changes

- Added section `3a. Reproducible harness preparation` to `tools/overnight/README.md`.
- Updated the `--out` default in the options table.

## 5. Remaining limitations or blockers

- No product test-only inbound seam exists; the documented path still uses the
  E-05 harness.
- The harness uses a static Xray configuration and does not validate live server
  switching, balancing, or subscription updates.
- No router or overnight test was run in this task.

## 6. Confirmation that no router or overnight test was run

Confirmed. This task changed documentation only.

## 7. Verification results

- Documentation search for stale paths and outdated defaults: completed.
- `git diff --check`: exit code 0.
- No executable code or tests changed.

## 8. Commit SHA and push status

- Commit hash: `99999971da10e6cf51cecf804a1370f19318cceb`
- Push status: pushed to `origin/work` by normal fast-forward after verification.
