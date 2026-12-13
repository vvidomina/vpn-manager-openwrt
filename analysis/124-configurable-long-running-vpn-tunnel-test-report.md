# Task 124 — Configurable Long-Running VPN Tunnel Test

Branch: `work`. No merge into `main`. No production code changes.

## Changes

- `tools/overnight/vpmon/duration.py` (new): duration parsing, presets, formatting.
- `tools/overnight/vpmon/storage.py` (new): Windows path conversion, timestamped run dirs, storage-failure fallback.
- `tools/overnight/vpmon/runner.py`: added `duration` to `Config` and `Summary`; run stops after the selected duration.
- `tools/overnight/vpmon/cli.py`: `--duration`, `--no-timestamp`, `--yes`; interactive selection; confirmation; storage handling; timestamped run dir.
- `tools/overnight/README.md`: usage examples and limitation note.
- Tests: `test_duration.py`, `test_storage.py`, `test_duration_runner.py`.

## Defaults

- Default duration: 10 hours (36000 s).
- Default output base: `D:\\VPN-Manager-Test-Results\\`.

## Verification

- Existing host test command: `sh tools/overnight/test.sh`.
- Python is not available in this environment, so tests could not be executed here; code was reviewed for syntax and consistency.

## Limitation

The harness uses a static Xray configuration. Changes to servers, profiles, routing or subscriptions during the test do not automatically change the running Xray configuration.
