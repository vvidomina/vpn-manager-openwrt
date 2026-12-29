# Task 225 target findings record (historical, 2026-12-29)

This record preserves the owner-supplied Task 225 report's status and findings. It is **not** independent verification: the raw target artifacts were not available for inspection in Task 226, and no router operation was performed.

## Environment and report status

- Target: Xiaomi AX3000T, OpenWrt 25.12.6, Linux 6.12.112, AArch64.
- Task 225 reported that it did not modify repository sources or Git.
- Phase 6 remains **NOT ACCEPTED**.

## Major findings (open at Task 225 close; corrected in Task 226 code, not re-tested on target)

- **I-1 — `config.apply` fails while VPN is active.** Operation `op-3` failed at `P4_START_ENGINE` with `VM_ERR_CONFLICT: xray.lock: engine already running (lock_held)`; rollback failed with the same lock conflict; the transaction entered `rollback_failed`; the daemon reported `DEGRADED`, `ready=false` and a policy emergency state. The first `config.recover` also failed because Policy Manager reported a mismatched, unknown or emergency state. A later service stop/start performed startup recovery and restored the previous transaction state.
- **Unresolved lead:** the report includes an unexplained `op-4` `config.apply` entry. Task 225 did not establish its source; Task 226 does not attribute, dismiss or reproduce it. It remains an observability/concurrency lead for target review.
- **I-2 — explicit recovery fails after component-start failure.** After a component-start failure, `vpnmanager.config.recover` returned `VM_ERR_INVALID_STATE: core.start: ядро уже запущено`. A service stop/start was required instead of completing through the explicit recovery API.
- **I-3 — immediate stop/start races Xray lock release.** With persisted `intent=enabled`, an immediate clean stop followed by start intermittently failed with `VM_ERR_CONFLICT: xray.lock: engine already running (lock_held)`; a repeated cycle after a delay succeeded. A fixed delay is not an acceptable correction.

## Procedure deviation recorded by the Task 225 report

The report states that the Test Build was assembled into and installed as `vpnmanager-0.2.0-r3.apk`, and that package `postinst` enabled and started the service. That conflicts with the later permanent owner requirements D-57–D-60:

- APK is produced only for an official release; a Test Build is not an APK (D-59).
- Test Build installation, update and reboot must not enable autostart or start VPN Manager automatically (D-60).
- Test Build install/removal must use only audited `tools/` scripts; manual cleanup is not a substitute (D-58).

The report also records manual removal of empty directories and a lock file, followed by `fw4 reload`, after `tools/test-remove.sh` completed. This is evidence that the tested removal workflow did not account for every owned residual at that time. The historical report is preserved as written; no router cleanup was performed by Task 226. Task 226 Stage B corrects the tooling and adds isolated host regression coverage.
