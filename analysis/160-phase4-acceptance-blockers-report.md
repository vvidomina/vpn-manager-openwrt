# Task No. 160 — Phase 4 Acceptance Blockers Report

**Date:** 18.12.2026. **Branch:** `work`. **HEAD:** `e5db718fde989556fd1e8778a2c6f0eb1fa5946e`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`).

## 1. Summary

Task 160 closed the product `direct_on_failure` blocker (Workstream A) and verified the production APK lifecycle path (Workstream C). Workstreams B and D remain PARTIAL: target stale/API-error/deadline/unreadable branches were not safely induced, and W-03 remains based on Task 157 measurements. Phase 4 remains BLOCKED, not accepted, not merged into `main`.

## 2. Builds

- Test Build: `20261218T170000Z-e5db718`, commit `e5db718`, Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- Production APK: `vpnmanager-0.2.0-r3.apk`, SHA-256 `7060c0cb5a32e049fa85ee14f1052ac8aafd7b162b5bed08e97e6146cab0ea3e`, vpnmand SHA-256 `6428691cca9e696be55d657dd11d9ac6ca030c57ab7700e82258a0f4ab835d36`, pinned Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.

## 3. Workstream A — direct_on_failure

Implemented `vpnmanager.config.get/set/validate` with strict boolean patch, required integer `expected_revision`, saved-only semantics and `PendingReconnect` while Xray runs. Target verification:

- saved `direct_on_failure=false`;
- Xray PID unchanged;
- `config_state=PendingReconnect`;
- after disable/enable, `fallbackTag:blackhole` and `application_state:applied`.

## 4. Workstream B — Observatory fault states

Host tests pass (`TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown`, `TestClassifyErrorCodes`). Target stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches were not safely induced. Unreadable settings cannot be induced as root because root bypasses file mode; host tests cover the branch.

## 5. Workstream C — lifecycle, recovery and package safety

Production APK installed, started, served `vpnmanager.config`, and removed cleanly. No `vpmtestctl` in the APK. No residual vpnmand or Xray after removal. Pre-deinstall waits for vpnmand stop.

## 6. Workstream D — W-03 measurements

No new target measurements were taken in Task 160. Task 157 measurements remain valid: Xray RSS 30.7-31.8 MB, vpnmand RSS ~18.5 MB, CPU ~0.39 s over 268 s, loadavg 0.07-0.11, cycle ~300 s. W-03 remains PARTIAL.

## 7. Host verification

`go test ./internal/api ./internal/engine ./internal/ubus ./internal/config -count=1` passed. `gofmt` and `git diff --check` passed.

## 8. Restoration

Router restored to the Task 160 pre-test state: `/etc/vpnmanager` hashes match the pre-test backup, no vpnmand or Xray running, temporary root password removed, temporary test files removed. `/tmp/vpm160-backup` and `/tmp/vpmtools` remain.

## 9. Conclusion

Workstream A and C are target-verified. Workstreams B and D remain PARTIAL. Phase 4 remains BLOCKED and is not accepted or merged into `main`.
