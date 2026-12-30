# Task 234 — Complete Full Removal with Explicit Resource Ownership

Status: implemented and host-tested on `work` only. Task 234 is not owner-accepted, Task 231 is not owner-accepted, and Phase 6 is NOT ACCEPTED. No router operation, APK build, target test or independent audit was performed.

## Git state and authority

- Initial: branch `work`, HEAD `0719236891b83922771479ec3dede497e68aaf04`, clean worktree, `work = origin/work`. `main = origin/main = 4ce3471c5468049f7b92ef388629e0520783b4af` and remained unchanged.
- `AGENTS.md` was reread and is untouched (no diff). Go, package, init and Xray sources are untouched; `tools/test-install.sh` is untouched.
- Implementation commit: `bd31e4d5d0af3c1cf988706bd0f8795c50f6619a` (`Task 234: complete full removal with explicit ownership`). This report is added in the follow-up report commit; the final pushed `work` SHA is recorded in the completion summary.

## Verified fixed-path ownership inventory

Every entry was checked against current Go source and storage references before implementation:

- `/etc/vpnmanager/`: `settings.json`, `config.json`, `backup/config.json.pre-migration` (`internal/bootstrap/bootstrap.go`); `settings.candidate.json`, `settings.confirmed.json`, `settings.candidate.lock` (`internal/config/candidate.go`); `devices.json`, `devices.json.pre-migration` (`internal/devices/model.go`); `profiles.json`, `assignments.json` (`internal/profiles/model.go`); `subscriptions.json`, `servers.json` (`internal/subscriptions/model.go`); `audit.jsonl`, `audit.jsonl.1` (`internal/audit/audit.go`); `xray/config.json` (`internal/engine/engine.go`).
- `last-good/<snapshot-id>.json` under the narrow rule below (`internal/config/lastgood.go`, `internal/txn/workflow.go`).
- `/tmp/vpnmanager/`: `runtime.json` (`internal/bootstrap/bootstrap.go`) and `tx/journal.json`, `tx/previous-settings.json`, `tx/previous-xray.json`, `tx/previous-marker.json` (`internal/txn/manager.go`).
- `/var/run/vpn-manager/`: `xray.lock`, `xray.pid` (`internal/xray/process.go`) and `subscriptions.lock` (`cmd/vpnmand/main.go`, `pathsFor()`).
- `/var/log/vpnmanager/`: `vpnmanager.log`, `xray/access.log`, `xray/error.log` (`internal/logs/logs.go`) and their `.1.gz` rotated names (active names plus `.1.gz` from `files/etc/logrotate.d/vpnmanager`, `rotate 1`, `compress`, `copytruncate`).
- `/etc/vpnmanager-test/manifest.json`, fixed Test Build payload from the validated manifest or fixed allowlist, exact owned rc.d links and the exact owned cron line under `/etc/crontabs/root`.
- `/tmp/vpnmanager-test/`: fixed staging files derived from `testbuild_sources` under the Test Build layout; staging parent directories are candidates only for empty `rmdir`.

`schema.json` is excluded because current Go storage does not create it. Temporary patterns are excluded from cleanup: `.tmp-*`, `.xray-*.json`, `.manifest-*`, `manifest.json.tmp.*`, `.vpnmanager-cron-*`.

## Narrow snapshot filename rule

Production snapshot ID generation is `internal/txn/workflow.go` `newSnapshotID()`: `lg-` + 32 lowercase hex characters, or fallback `lg-` + decimal Unix nanoseconds + `-` + decimal Unix seconds. `internal/config/lastgood.go` `SnapshotFileName()` writes `last-good/<id>.json`; the broader `ValidSnapshotID()` grammar is not used as the deletion allowlist.

Implemented rule (`snapshot_name_owned` in `tools/test-remove.sh`): regular direct child of a real `last-good/` directory matching `^lg-([0-9a-f]{32}\.json|-?(0|[1-9][0-9]*)--?(0|[1-9][0-9]*)\.json)$`. It preserves signed Go `%d` decimal semantics, near-match and uppercase names, directories and symlinks with matching names, and never recurses into `last-good/`.

## Unknown content, symlinks, directories and recovery

- Preflight collects only known candidate regular files; parent-safety, real-path, root-owner and APK-ownership checks run before destructive mutation. Symlinks, non-regular objects, APK-owned or unknown-owner candidates refuse with 4 or are preserved as unknown as applicable.
- Known files are still removed when unknown siblings exist. Unknown files, nested directories, symlinks and listed temporary patterns are preserved without traversal or following; symlink targets are untouched.
- Known directories are removed only with `rmdir`, deepest first, when empty. Non-empty directories remain.
- If unknown content remains in a managed cleanup directory, cleanup returns exit 8 with no full-success message and preserves recovery information: valid manifest becomes `partial-remove`; an unusable manifest is preserved byte-for-byte; no manifest is invented when missing. After unknown content is removed manually, retry completes.
- The same semantics apply with valid, missing and unusable manifests. Ordinary removal still preserves `/etc/vpnmanager/`, logs and runtime and removes only eligible Test Build payload/staging.

## No recursive cleanup or traversal evidence

- `tools/test-remove.sh` has no `scan_managed_root()` and no `remove_tree()` call. Its only recursive `rm -rf` is the `mktemp` work-directory cleanup trap (`cleanup() { rm -rf "$WORK"; }`), not an application data root.
- `grep -Rn remove_tree tools/` reports `tools/lib/common.sh:602` (definition) and only `tools/test-install.sh:285,288,353` calls (isolated staging cleanup).
- No `find` invocation exists in `tools/test-remove.sh` (it appears only in the required-command list); no wildcard deletion of data roots is used.
- The full-removal paths call shared `prepare_data_cleanup`, `remove_planned_files`, `remove_planned_dirs` and manifest-last helpers with explicit paths.

## JSON PRESENT / ABSENT / UNKNOWN

`tools/lib/common.sh` keeps native `jsonfilter` and adds only minimal `-t` structural helpers (`json_collection_shape`, `json_field_types`) on top of one equality query per owned resource. `jsonfilter -t` separates multiple type names with a backslash; the helpers normalize that separator to spaces before checking. Requirements: valid empty collections are ABSENT; owned present resource is PRESENT; valid foreign records and extra fields are accepted; unexpected top-level or record shape, malformed JSON, command failure, parser failure or missing tool return UNKNOWN. UNKNOWN and PRESENT block installer; UNKNOWN blocks ordinary and full remover before destructive changes or manifest changes (admission state is also preflighted before mutation). Tests cover empty collections, foreign/extra fields, malformed JSON, command failure, missing nft/ip/jsonfilter, unexpected shape for all four resource types, installation/removal refusal without data or manifest change, and retry.

## Host verification

Environment: WSL2 Ubuntu 24.04, repository `/home/user/work/vpn-manager-openwrt`, `VPNM_TEST_JSONFILTER=/home/user/bin/jsonfilter`.

- `sh -n tools/test-install.sh` — exit 0
- `sh -n tools/test-remove.sh` — exit 0
- `sh -n tools/lib/common.sh` — exit 0
- `sh -n tools/test-lifecycle.sh` — exit 0
- `sh tools/test-lifecycle.sh` — exit 0, `RESULT pass=390 fail=0 blocked=0`; log written to `/tmp/t234-lifecycle.log` during the run (WSL `/tmp` is ephemeral between sessions).
- `git diff --check` — exit 0 before commit.

No Go build or ARM64 build was required because Go source is unchanged.

## Changed files and line counts

Implementation commit `bd31e4d`: `ROADMAP.md` (+1), `analysis/71-lifecycle-scripts-spec.md` (81 lines changed), `tools/lib/common.sh` (+54), `tools/test-lifecycle.sh` (179 lines changed), `tools/test-remove.sh` (346 lines changed), totaling 536 insertions and 125 deletions before this report. Final line counts: `tools/test-remove.sh` 714, `tools/lib/common.sh` 747, `tools/test-lifecycle.sh` 711, `tools/test-install.sh` 370 (unchanged). `analysis/242-task234-complete-full-removal-ownership-report.md` is this report.

## Limitations and unverified behavior

Host lifecycle checks use an isolated root and command stubs; they do not prove router compatibility, OpenWrt/BusyBox runtime behavior, real `nft`/`ip`/fw4 output, Xray service behavior or hardware testing. No APK/IPK build, router install/removal, activation, reboot, UCI/firewall/routing/DNS/conntrack change, network test or independent audit was done. Task 234, Task 231 and Phase 6 acceptance remain owner decisions.
