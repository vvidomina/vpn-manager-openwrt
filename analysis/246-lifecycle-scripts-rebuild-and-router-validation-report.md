# Task 246 — Test Build Lifecycle Scripts Rebuild and Router Validation Preparation

Date: 2026-12-30. Branch: `work`. Baseline commit: `b807b8d7e5c926a61ee2dbcdfabbf920dc52a870`. This task rebuilt `tools/test-install.sh` and `tools/test-remove.sh` and prepared safe router validation. It did not change `main`, `AGENTS.md` or `tools/build-test.sh`.

## 1. Summary and status

- New lifecycle entrypoints and a shared safety module were written from scratch from the task requirements, `analysis/71-lifecycle-scripts-spec.md`, `analysis/243-task237-dynamic-last-good-filename-prefix-report.md`, `analysis/245-task239-manual-cleanup-and-clean-state-report.md` and the current product source.
- Host lifecycle tests: **222 PASS, 0 FAIL, 0 BLOCKED**. The suite exercises valid install, manifest/source refusal, ownership conflict, rc.d refusal, no service start or interception, ordinary preservation of data and both snapshot formats, full-removal confirmation, Task237-prefixed snapshot removal, foreign/unknown preservation, symlink safety, partial-failure recovery and idempotence.
- ARM64 Test Build layout built successfully with the pinned Xray binary hash. `BUILD_ID=20261230T180640Z-b807b8d`, 17 payload files, output `build/task246` (ignored, not committed).
- Application-scoped read-only baseline backup was created outside the repository and verified. It contains shared system control snapshots and 57 explicit application-path absence markers; the baseline has no VPN Manager user data to archive.
- Read-only Stage A checks passed. The router baseline is clean: packages absent, application directories and payload absent, no owned cron or rc.d link, admission rule absent, no policy table/rule/route, `fw4 check` passes, SSH/ubus/uhttpd/dropbear/rpcd/crond are available, local HTTP root returns 200.
- Stages B–E (install, ordinary removal, reinstall, full removal) were **not performed**. The owner message includes `работу на роутере разрешаю`, but `AGENTS.md` §6 requires explicit approval that names the operations and scope, and the task requires explicit permission for each state-changing stage. Only read-only inspection and backup were performed. The exact commands and expected results are in sections 10–11.
- No firewall reload/restart, reboot, UCI/network/DNS/conntrack change, service start, APK operation, policy activation or traffic test was performed.

Status: **Implemented: yes. Host-tested: yes. Built: yes. Independently audited: no. Hardware-tested (this task): no. Owner-accepted: no. Phase 6: NOT ACCEPTED.**

## 2. Requirements and decisions used

1. **No firewall activation.** Task §4 overrides the older spec step that reloaded the firewall during removal. The scripts never call `fw4 reload`, `fw4 restart`, `fw4 start` or any firewall service action. They never edit or delete `/var/run/fw4.state`, add cleanup for it, or require its absence. Install and removal inspect the live admission rule read-only and refuse with exit 8 if it is present or unknown, because no reload is allowed to clear it.
2. **Ownership without a second registry.** Dynamic files under `/etc/vpnmanager/last-good` use the unique `ovpnmngr_`/legacy snapshot grammar; application data uses a fixed explicit file inventory derived from current storage code; payload uses the fixed 17-file allowlist from `tools/build-test.sh`; system integration uses exact paths/lines only. Ambiguous ownership refuses before mutation.
3. **Source-verified ownership additions.**
   - Persistent transaction files really live under `/etc/vpnmanager/tx/{journal.json,previous-settings.json,previous-xray.json,previous-marker.json}` because `cmd/vpnmand` passes the persistent store to `internal/txn`. Both persistent and runtime `/tmp/vpnmanager/tx/*` files are in the full-removal inventory.
   - Subscription autoupdate uses the exact marker `# vpnmanager-autoupdate` (`internal/subscriptions/manager.go`). Ordinary removal removes only the exact Test Build `# vpnmanager-logrotate` line and **preserves** the exact autoupdate line and every unrelated/near-match line. Full removal removes the exact logrotate and exact owned autoupdate lines; near-match and unrelated lines are preserved.
4. **Task237 snapshots.** Snapshot matching accepts `last-good/lg-<snapshot-id>.json` and `last-good/ovpnmngr_lg-<snapshot-id>.json` only when the stripped ID matches the narrow generator grammar: 32 lowercase hex characters, or Go `%d` decimal `<ns>-<s>`. Ordinary removal preserves both formats. Full removal removes both formats. Uppercase, near-match names, directories and symlinks are preserved.
5. **Single shared safety module.** `tools/lib/common.sh` contains ownership, allowlist, manifest, policy, process, cron and snapshot safety helpers. Two entrypoints still remain public. This is materially safer than duplicating those checks in two self-contained scripts and remains one implementation, not competing implementations. No new ownership database or JSON inventory was added.
6. **First install on a clean router.** The manifest helper is taken from the source payload (`$ROOT_SRC/usr/libexec/vpnmanager/vpmtestctl`) before any target file exists; fallback is the installed helper or `VPNM_TEST_HELPER`. No helper package or extra dependency is required.
7. **Strict manifest and recovery semantics.** Manifest schema validity alone is not enough; status/file-state consistency is checked. Install recovery preserves matching installed files and carries forward only allowlisted `created_dirs` from the interrupted manifest. The remover defers deleting the manifest helper until finalization so it can still write `partial-remove` after payload, unknown-content or cron failures. Ordinary removal keeps changed payload files, marks `preserved` and exits 8. Unusable manifests under `--all` use the fixed allowlist and fixed data inventory and are preserved byte-for-byte until cleanup completes.
8. **No rc.d creation/adoption.** The installer never creates or enables `/etc/rc.d` links and refuses any link that points to the VPN Manager init. Removal also refuses such a link without deleting or modifying it. The init script is installed as payload only; procd integration is preserved unchanged.
9. **No start/no interception.** Install copies files only. No `vpnmand`, Xray, service start, `fw4`, UCI, route or DNS action is performed. The host test payload binaries write a marker if executed and no marker is seen.
10. **Tri-state policy inspection compatibility.** On the target, OpenWrt `jsonfilter` returns rc 1 for an empty collection/no match. The host-built test `jsonfilter` returns rc 0 with empty output. The scripts treat both as ABSENT only for the validated empty collection/no-match cases, and never treat empty output as a match; malformed JSON/tool failure remains UNKNOWN and fails closed.

## 3. Files changed

- `tools/lib/common.sh` — rewritten shared safety module.
- `tools/test-install.sh` — rewritten installer entrypoint.
- `tools/test-remove.sh` — rewritten removal entrypoint.
- `tools/test-lifecycle.sh` — replaced with focused lifecycle suite (222 checks).
- `analysis/246-lifecycle-scripts-rebuild-and-router-validation-report.md` — this report, backup procedure and runbook.
- `ROADMAP.md` — Task 246 status entry.

No changes to `AGENTS.md`, `tools/build-test.sh`, `main`, Go source, payload layout or approved product behavior.

## 4. Implemented lifecycle behavior

### 4.1 Installer (`tools/test-install.sh`)

Preflight validates: root; source directory/BUILD/install-manifest layout; 6-field manifest lines; exact payload allowlist, modes, SHA-256 and source-root file set; no symlinks/unsupported source types; duplicate paths/sources; no symlink parent except approved system `/var -> /tmp` and `/var/run -> /tmp/run`; package `vpnmanager`/`xray-core` absent; no matching `/etc/rc.d` link; no running `vpnmand`/Xray and free Xray lock; crontab type/symlink safety; no residual policy nft table, ip rule/route table 1000; admission rule absent; target existence rules.

Existing manifest: same build/id/status `installed` is an idempotent no-op after verifying every file hash and cron line; differing build refuses 4; `installing`/`partial-install` allows recovery only for matching files; changed/unexpected content refuses 4; unrelated manifest directory content refuses 4; invalid/inconsistent manifest refuses 6.

Mutation: writes manifest `installing`; installs files in three passes (init/vpnmand/xray last) via same-directory temp copy, SHA verification, chmod, sync and atomic rename; updates manifest states; ensures exactly one exact logrotate cron line preserving all other lines, mode 0600, reloads cron only when running; writes `installed`; does not create rc.d links or start services. Failure writes `partial-install` and exits 8; rerun recovers matching files and retained created dirs.

### 4.2 Remover (`tools/test-remove.sh`)

Ordinary mode requires a valid manifest. It plans payload by manifest and actual SHA/owner/type; changed payload is preserved, marked `preserved` and exits 8; missing payload is skipped. It verifies init SHA before invoking stop, stops only through the verified init/procd path (test root models stop as no-op), verifies no vpnmand/Xray and free lock, removes exact payload files, staging files, empty staging/created directories, only the exact logrotate cron line, then manifest last. User data, both snapshot formats, logs, runtime, locks, autoupdate cron line, unknown content and shared files remain.

Full mode requires both `--all` and `--confirm-delete-data` (non-interactive without flag exits 7; flag without `--all` exits 2). It removes the explicit fixed data/log/runtime/lock inventory including both snapshot formats and persistent/runtime transaction files, exact logrotate + autoupdate cron lines, allowlisted payload, staging files, empty explicit directories and manifest last. Unknown files, symlinks and targets, near-match snapshots, cron temp files, unrelated cron lines, foreign files and shared configuration stay untouched. With a missing/unusable/inconsistent manifest, `--all` uses the fixed allowlist/inventory, preserves the unusable manifest byte-for-byte until other cleanup succeeds, and is idempotent when already clean. `removing`/`partial-remove` retry behavior: ordinary refuses incomplete removal; `--all` continues. Interrupted cleanup marks valid manifests `partial-remove`; unknown leftover content exits 8 and can be retried after manual removal.

Exit codes used: 2 argument error; 3 source/environment error; 4 ownership/conflict/symlink/rc.d/APK/owner refusal; 5 process/lock/stop refusal; 6 manifest invalid/missing/inconsistent/unsupported; 7 missing full-removal confirmation; 8 policy/admission refusal or partial cleanup; 0 success.

## 5. Ownership model

| Resource class | Ownership rule | Ordinary removal | Full removal |
|---|---|---|---|
| Test Build payload (17 exact paths) | Fixed allowlist + manifest + actual SHA/type/uid + APK check | Remove matching; preserve changed (exit 8) | Remove matching/changed allowed; unusable manifest uses allowlist |
| User data `/etc/vpnmanager/*` fixed files | Explicit storage-contract paths; root-owned regular files; no symlink parents | Preserve all | Remove exact files; unknown preserved |
| Last-good snapshots | Direct regular children matching `lg-` or `ovpnmngr_lg-` narrow generator grammar | Preserve | Remove both owned formats; near-match/dir/symlink preserved |
| Logs `/var/log/vpnmanager/*` and rotated logs | Fixed list from logrotate config | Preserve | Remove exact files when empty/root-owned |
| Runtime/locks `/tmp/vpnmanager/*`, `/var/run/vpn-manager/*` | Fixed list; lock verified free after stop | Preserve | Remove exact files and empty dirs |
| Persistent tx `/etc/vpnmanager/tx/*` | Fixed list from persistent store use | Preserve | Remove exact files |
| Installer staging `/tmp/vpnmanager-test/*` | Fixed staging file/dir list | Remove known staging files/empty dirs | Same; unknown staging preserved |
| Cron `/etc/crontabs/root` | Exact logrotate line; exact autoupdate line separate | Remove logrotate only; preserve autoupdate/unrelated | Remove exact logrotate + exact autoupdate; preserve unrelated/near-match |
| `/etc/rc.d` link to VPN Manager init | Never owned/created/adopted | Refuse before mutation; never delete | Refuse before mutation; never delete |
| Firewall include `/usr/share/nftables.d/.../90-vpnmanager-tproxy.nft` | Test Build payload file | Remove file; no firewall reload | Remove file; no firewall reload |
| Live admission rule / policy residuals | Read-only tri-state inspection | Require admission absent; require policy clean | Same |
| `/var/run/fw4.state` | Shared transient firewall cache | Never touch | Never touch |
| APK packages/files | Package-owned | Refuse coalescing/ownership (4) | Refuse ownership (4) |

`ovpnmngr_` is the dynamic prefix inside application-owned snapshot directories. Static exact paths/identifiers cover system integration. No manifest is treated as permission to delete an arbitrary path.

## 6. Host test evidence and limitations

Command (WSL2 Ubuntu, repo at `/home/user/work/vpn-manager-openwrt`):

```sh
VPNM_TEST_JSONFILTER=/home/user/bin/jsonfilter VPNM_TEST_SHELL=dash \
  sh tools/test-lifecycle.sh
```

Result: `RESULT pass=222 fail=0 blocked=0`. Static checks: `sh -n` for all four shell files passed; `git diff --check` passed. `shellcheck` is not installed in the approved WSL environment and was not run.

Coverage mapping to the 12 required risks:

1. Valid install — fresh install, 17 files, manifest valid, helpers/owners/modes, no rc link, cron, stale fw4.state hash.
2. Invalid/missing/inconsistent manifest — source SHA, target allowlist, BUILD, non-empty manifest dir, existing target, corrupt manifest ordinary/full, schema-valid but status-inconsistent manifest.
3. Conflicting/ambiguous ownership — existing target, APK-owned/unknown file, non-root managed root, residual policy, malformed JSON, missing jsonfilter.
4. Existing rc.d link — installer and remover refuse 4; link and payload unchanged; no adoption/deletion.
5. No start/interception — stub payload markers absent; no firewall activation stub calls; no rc link; stale fw4.state unchanged.
6. Ordinary preservation — settings, subscriptions, servers, audit, Xray config, logs, locks, persistent tx, both snapshot formats, autoupdate cron, foreign file; manifest removed.
7. Full confirmation — `--all` alone exits 7; `--confirm-delete-data` alone exits 2; dry-run 0.
8. Full deletion — both `lg-*` and `ovpnmngr_lg-*` hex/decimal snapshots, fixed data/tx/logs/locks, exact cron lines, roots removed.
9. Unknown/foreign untouched — unknown dirs/files/staging, near-match/uppercase/dir/symlink snapshot names and symlink targets, cron temp and near-match lines, foreign outside file, malformed policy entries.
10. Symlink safety — snapshot symlink, symlinked payload parent refusal, target outside untouched, parent-safety refusal.
11. Partial failure/recovery — install failure exits 8, status partial-install, rerun recovers files and retained dirs, cleanup removes pre-failure created dirs; incomplete full removal exits 8, preserves manifest partial-remove, retries; cron publish failure preserves crontab/manifest, retries.
12. Idempotence — reinstall same build no manifest/payload change/no cron duplicate; repeated full cleanup exits 0; ordinary removal without manifest exits 6; unusable/inconsistent manifest full cleanup idempotent path.

Limitations: this is isolated-root host evidence with stubbed process/cron/firewall/policy commands and a host-built `jsonfilter`. It does not prove router behavior, procd lifecycle, real netlink/nftables inspection, real cron reload, or hardware recovery. It also does not simulate power loss. No router hardware test was run in this task.

## 7. ARM64 build evidence

Environment: WSL2 Go `go1.27.5 linux/amd64`. Pinned Xray binary was reused from the existing approved task build artifact and verified before use:

- `XRAY_BIN=/home/user/work/vpn-manager-openwrt/build/test/task226-ab5e847/root/usr/bin/xray`
- Size `30015648` bytes, mode `755`, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` — matches the `openwrt-arm64` pinned value in `tools/xray/manifest.json`.

Command:

```sh
cd /home/user/work/vpn-manager-openwrt
XRAY_BIN=/home/user/work/vpn-manager-openwrt/build/test/task226-ab5e847/root/usr/bin/xray \
OUT=build/task246 VERSION=0.2.0-lifecycle sh tools/build-test.sh
```

Result: exit 0; `BUILD_ID=20261230T180640Z-b807b8d`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=b807b8d7e5c926a61ee2dbcdfabbf920dc52a870`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-30T18:06:43Z`; 17 payload files; output `build/task246` (ignored). Artifact hashes: `vpnmand` `2f353aeaa9fc2e95ce9076c175c2a3e854bfd0159f6651558fef034450242890`; helper `vpmtestctl` `3ca53ed78c445056cb8c816a73801558a6bc4145b374cfd02f1ef6dd04739f08`; `xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`. **Note:** Go payload source and HEAD were `b807b8d`; the working tree also contained shell lifecycle changes (not part of the build payload). The final task commit does not change any Go payload source. Build output is not committed.

## 8. Baseline state and backup scope/verification

Read-only router baseline checks (AX3000T, `aarch64`, OpenWrt `25.12.6 r33311-981c978eff`, `mediatek/filogic`):

- `apk info -e vpnmanager` rc 1; `xray-core` rc 1.
- All six managed roots absent: `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`.
- All 17 payload paths absent; all 57 inventory paths absent; no named rc.d links; `/etc/crontabs/root` is 0 bytes mode 600 with 0 owned lines; no `vpnmand`/`xray` process.
- `fw4 check` rc 0; no `inet vpnmanager` nft table; no `vpnmanager:tproxy-input` admission rule; no table-1000 ip rule/route. `/var/run/fw4.state` is 2931 bytes and contains the known passive stale include reference; it was not edited.
- Management: SSH session works; `ubus call system board` rc 0; `dropbear`, `uhttpd`, `rpcd`, `crond` running; local HTTP root returns 200 (`/cgi-bin/luci/` returns 403 unauthenticated, expected); no reboot occurred.

### 8.1 Backup artifacts

- Backup directory: `/home/user/work/vpn-manager-backups/task246-20261230` (outside repository, mode 0700).
- Archive: `/home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz`, mode 0600, size **5204 bytes**, SHA-256 **`c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c`**, 25 archive members.
- Outer hash file: `/home/user/work/vpn-manager-backups/task246-20261230/SHA256SUMS`, mode 0600.
- Creation: read-only SSH collection from the router into a private disposable `/tmp` staging directory in WSL, then tar; no file was written on the router and no router state was changed. The staging directory was removed.
- Archive contents (relative paths only):
  - `metadata.txt` — collection timestamp, architecture, `/etc/openwrt_release`, APK package state.
  - `app/app-resource-inventory.txt` — 57 explicit application/payload/snapshot-root paths, all `absent`; cron line counts 0/0; rc.d VPN Manager links 0. No VPN Manager data existed to copy.
  - `shared/etc/config/{firewall,network,dhcp,system}` — shared/system-owned copies; not VPN Manager-owned.
  - `shared/etc/crontabs/root` — shared empty file.
  - `shared/etc/openwrt_release`, `shared/etc/rc.d.list`.
  - `shared/var/run/fw4.state` — shared transient cache snapshot, explicitly labelled shared/system-owned, **not** an application-owned backup resource; passive stale reference kept only for comparison and not restored automatically.
  - `shared/policy/{nft-tables.json,nft-input-chain.json,ip-rule.json,ip-route.json}` — read-only policy control snapshots.
  - `SHA256SUMS` — inner hashes of every archived file; `BACKUP-README.txt`.
- Verification performed: `gzip -t` passed; all members are relative with no `..`; inner `sha256sum -c` passed in staging and after extraction into a removed disposable `/tmp` directory; outer archive SHA-256 recorded and checked; mode checks passed. No archive contents/secrets were printed in reports or committed.
- Shared snapshot hashes: firewall `8facf17506c62bd19d537efaba50d9fd20a862688acf5158baac7191357cd06e`, network `bbe52b60917bbe17e23a0151e306220ba637fb38bf984e78566629ee17342ba4`, dhcp `024d98b73351eba780ca79bb4d85c3545d4b9366a82a841893b3139edf009744`, system `637af637795defc26d0febc4e7ac2bcf25e21b01154cab2ab90c094cc6203bba`, crontab `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` (empty), `/var/run/fw4.state` `de9f2a4a36990da448772f8779d085842447a8ad0b00e2cbc3b01652d091eee6`, openwrt_release `3ddf59489ec7d24f02ba3aeb4ee0d6f6315e3223f24875837e9361bb3cacc70c`, rc.d list `9e3a844ce76e46714d14da71e5b0a3c55a0f4ad9a0b77993660d1cac8186adb8`, nft tables `f83d229de79a21f8c4b1993f5feda9d6279c2f284fec9da12906cea5fc8884cd`, nft input chain `be0fefdb448b690116b8e36ac5b076a38fd15cbdbc71ea747735e2630b3d5b01`, ip rule `e79a76eff86a78de4ce5d38c6277dbafbab227656214e1e116d9ac63597dbb9d`, ip route `6adfdf197211433a2f889c668d3c50e739de4c8c807775e007ee22a772f89192`.
- Backup limitation: because all application roots were verified absent, the archive contains absence markers instead of VPN Manager user data. If Stage A ever finds application data present, stop and collect the exact owned `/etc/vpnmanager`, logs, runtime and snapshot files into the same archive before installation; do not assume absence.

### 8.2 Reproducible backup procedure

Run from WSL where the `ax3000t` SSH alias works (read-only; no router mutation):

1. `umask 077`; create private staging `STAGE=$(mktemp -d /tmp/task246-backup.XXXXXX)` and trap removal; `mkdir -p "$STAGE/shared/etc/config" "$STAGE/shared/etc/crontabs" "$STAGE/shared/var/run" "$STAGE/shared/policy" "$STAGE/app"`.
2. Over `ssh -o BatchMode=yes ax3000t 'sh -s'`, write `metadata.txt` (`date -u`, `uname -m`, `/etc/openwrt_release`, `apk info -e vpnmanager` rc, `apk info -e xray-core` rc).
3. Over SSH write `app/app-resource-inventory.txt`: for each of the 57 explicit paths in `tools/lib/common.sh` data/payload inventories plus the six roots and `last-good`, print `path|absent` (or actual type/hash if present — stop and extend backup if present), plus exact cron logrotate/autoupdate line counts and matching rc.d link count.
4. Copy shared files with `ssh ax3000t "cat /<path>" > "$STAGE/shared/<path>"` for the seven paths in §8.1, `ls -1 /etc/rc.d`, `nft -j list tables`, `nft -j list chain inet fw4 input`, `ip -j -4 rule show`, `ip -j -4 route show table all`.
5. Add `BACKUP-README.txt`; generate `SHA256SUMS` with `find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum`; verify with `sha256sum -c`.
6. Create `TASK_DIR` mode 0700; `tar -C "$STAGE" -czf "$TASK_DIR/router-baseline-shared-and-inventory.tar.gz" .`; chmod 0600; verify `gzip -t`, member path safety, extraction + inner hash check; save outer `sha256sum` to `SHA256SUMS` mode 0600; remove staging.

## 9. Failure and recovery analysis (pre-installation)

- **Startup intent/autostart:** `etc/init.d/vpnmanager` has `START=95`, `STOP=10`, `USE_PROCD=1`, but installation does not enable it and does not create `/etc/rc.d/S95vpnmanager`; the service is not started and `vpnmand` is absent. A reboot therefore does not start VPN Manager from this Test Build. Start requires an explicit test action.
- **Partial installation:** before mutation the installer validates all inputs and preflights ownership/policy/processes. Interruption after manifest creation leaves `installing` or `partial-install`. Rerunning the same build verifies each file SHA, keeps matching files, installs missing files and carries forward allowlisted created directories; it refuses changed or conflicting content. If recovery is impossible because the source is gone, the documented path is a valid `partial-install` manifest as recovery information; the remover deliberately refuses status `partial-install` rather than inventing rollback ownership. This is an explicit limitation, not hidden cleanup.
- **Partial removal:** failures during payload/data/deletion or cron leave a valid manifest (deferred helper allows `partial-remove`) and no success message. `--all --confirm-delete-data` retries known paths safely; unknown content must be removed manually before the directory can be empty. Ordinary removal refuses `removing`/incomplete state and points to `--all`. Full/ordinary completion removes the manifest last. Helper deletion and empty created-dir removal happen only after all other cleanup, so recovery information stays available for earlier failures.
- **Init/procd ownership and lock:** the remover never executes an init script whose SHA differs from the manifest. In the real path it calls only the verified `/etc/init.d/vpnmanager stop`, waits for `vpnmand` termination and lock release (20 s stop verification; flock probe for `/var/run/vpn-manager/xray.lock`), and never kills by name. The host suite models stop as a no-op and stubs process/lock states. The service was not running on the baseline.
- **Management access:** lifecycle scripts touch only exact application/payload paths, the exact crontab lines, and no UCI/network/firewall/routing/DNS configuration. Cron reload is invoked only when cron is running; cron is started/stopped/enabled never. SSH, LuCI/uhttpd, ubus/rpcd are not restarted. No reboot is needed for the planned sequence.
- **Firewall/routing state:** the scripts do not reload/restart firewall4. The include file is plain payload. Before install/removal, absence of the live admission rule and policy residuals is required; present/unknown refuses 8. The known passive `/var/run/fw4.state` is left untouched and is expected to remain until a separately authorized reload/reboot. A successful payload install is not firewall activation.
- **Data and full-removal confirmation:** ordinary removal preserves fixed user data, both snapshot formats, logs/runtime/locks, exact autoupdate cron line and unknown/foreign content. Full removal is irreversible, requires both `--all` and `--confirm-delete-data` (or exact TTY phrase), and deletes only the explicit fixed inventory plus owned snapshots; unknown/APK/symlink content remains and blocks full success with 8.
- **Determine previous operation state:** check `/etc/vpnmanager-test/manifest.json` presence/validity and helper status (`installing`, `installed`, `partial-install`, `removing`, `partial-remove`), payload hashes, managed roots, cron exact line counts, rc.d links, package state, active admission/policy state, and backup archive. There is no separate ownership registry. Exit codes 4/5/6/7/8 distinguish ownership, process, manifest, confirmation and partial/policy failure.

## 10. Router validation runbook (prepared, state-changing stages not executed)

Safety rules for all stages: run only over the existing SSH access; never call `fw4 reload/restart/start`, reboot, UCI changes, DNS/routing/conntrack changes or traffic tests; do not edit `/var/run/fw4.state`; do not create VPN data; do not run traffic tests. Each state-changing stage requires explicit owner permission naming that operation. Stop on any unexpected hash/diff/exit code and report before continuing.

### Transfer commands (prepared; not executed)

From WSL repo `/home/user/work/vpn-manager-openwrt`:

```sh
ssh ax3000t 'test ! -e /tmp/task246-run && mkdir -p /tmp/task246-run'
tar -C /home/user/work/vpn-manager-openwrt -cf - \
  tools/lib/common.sh tools/test-install.sh tools/test-remove.sh build/task246 \
  | ssh ax3000t 'tar -C /tmp/task246-run -xf -'
ssh ax3000t 'mv /tmp/task246-run/build/task246 /tmp/task246-run/build/test'
```

Expected: `/tmp/task246-run/tools/...` and `/tmp/task246-run/build/test/{BUILD,install-manifest.txt,root/}` exist; no router persistent file changed. At the end of Stage E, remove only this known transfer directory after verifying its path (`ssh ax3000t 'rm -rf /tmp/task246-run'` after confirming no other content), or leave it until reboot if uncertain; it is not part of VPN Manager ownership.

### Stage A — pre-install baseline (read-only; completed)

Commands: identity `uname -m`, `/etc/openwrt_release`; `apk info -e vpnmanager`, `apk info -e xray-core`; existence checks of six roots, 17 payload paths and rc.d links; `wc -c`/`grep -Fxc` crontab; `sha256sum /etc/config/{firewall,network,dhcp,system} /etc/crontabs/root /var/run/fw4.state`; `nft -j list tables`, `nft -j list chain inet fw4 input`, `ip -j -4 rule show`, `ip -j -4 route show table all`; `fw4 check`; `ubus call system board`; `pidof dropbear uhttpd rpcd crond`; local HTTP GET; create/verify backup per §8. Expected (observed): clean baseline in §8, all checks pass, backup hash matches, SSH/LuCI/ubus reachable. **Status: PASS (read-only); no router state changed.**

### Stage B — first installation (requires explicit named owner permission; NOT EXECUTED)

Commands:

```sh
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-install.sh --dry-run'
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-install.sh'
```

Expected: dry-run exit 0 with plan for 17 files and no changes; install exit 0; manifest `status=installed` with 17 files; all payload hashes match `build/test/install-manifest.txt`; no `/etc/rc.d` VPN Manager link; no `vpnmand`/`xray` process and no listener; cron has exactly one exact `# vpnmanager-logrotate` line, mode 0600, unrelated lines unchanged; shared `/etc/config/{firewall,network,dhcp,system}` and `/var/run/fw4.state` hashes unchanged from backup; no active admission rule, no policy table/rule/route; `fw4 check` rc 0; SSH/ubus/LuCI/uhttpd/rpcd/dropbear/crond still available. Verify via installed helper `/usr/libexec/vpnmanager/vpmtestctl validate-manifest /etc/vpnmanager-test/manifest.json`, `get ... status`, hash comparison, `pidof`, `ls /etc/rc.d`, `nft`/`ip` read-only queries, `ubus`, and local HTTP. Do not start the service or activate policy.

### Stage C — ordinary removal (requires explicit named owner permission; NOT EXECUTED)

First record read-only hashes/state of any existing `/etc/vpnmanager` data (expected absent on clean baseline; if present, record all files and both snapshot formats before removal), cron lines, shared hashes and management state. Commands:

```sh
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-remove.sh --dry-run'
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-remove.sh'
```

Expected: exit 0; payload, `/lib/upgrade/keep.d/vpnmanager`, manifest, `/etc/vpnmanager-test` and `/tmp/vpnmanager-test` removed; exact logrotate cron line removed, unrelated and exact autoupdate lines preserved; all pre-existing user data/snapshots (both prefixes), logs, runtime, locks, unknown/foreign files remain byte-for-byte; shared config hashes and `/var/run/fw4.state` unchanged; no rc.d link; no service start/stop side effects beyond safe verified stop; management access intact. On this clean baseline there is no pre-existing VPN Manager user data: record that absent state was preserved; do not create test data without separate approval. Re-running ordinary removal without manifest must exit 6 and change nothing.

### Stage D — second installation (requires explicit named owner permission; NOT EXECUTED)

Repeat Stage B commands and checks after Stage C. Expected: fresh install exit 0 with no conflicting owned resources from Stage C; same manifest/payload/cron/inactive-state/shared-hash checks; existing user data (if any) unchanged; no service start or firewall activation.

### Stage E — confirmed full removal (requires explicit named owner permission; NOT EXECUTED)

Commands:

```sh
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-remove.sh --all --dry-run'
ssh ax3000t 'cd /tmp/task246-run && sh tools/test-remove.sh --all --confirm-delete-data'
```

Expected: dry-run exit 0; confirmed full removal exit 0; all six managed roots, payload allowlist files, manifest, fixed data/log/runtime/tx/lock files, both `lg-*` and `ovpnmngr_lg-*` snapshots, exact logrotate + autoupdate cron lines removed; unrelated/near-match cron lines, foreign files, shared configs and `/var/run/fw4.state` unchanged; no rc.d link; management access intact; `fw4 check` still rc 0; no firewall reload/reboot. Verify with helper/state checks before deleting transfer directory. Repeating `--all --confirm-delete-data` when clean must exit 0 as idempotent no-op.

## 11. L1/L2/L3 defect status and router operations not performed

- **L1 Defect 1 (false own-fwmark conflict, `7fa71afd`):** historical Task214 hardware evidence only; **not revalidated** in this task because no firewall reload/activation or policy test was authorized.
- **L2 Defect 2 (domain routing under TPROXY, `5c15cf6f`):** historical Task214 hardware evidence only; **not revalidated**; no Xray/TPROXY/traffic activation was performed.
- **L3 Defect 3 (empty `domainStrategy` rejection):** existing host/compiler regression evidence; no new router behavior evidence; no router claim.
- Router operations **not performed**: Stage B install, Stage C ordinary removal, Stage D reinstall, Stage E full removal; no service start, no VPN/policy/firewall activation, no firewall reload/restart, no reboot, no UCI/DNS/routing/conntrack change, no APK/IPK operation, no traffic test. Traffic device preflight (all non-Samsung devices Always DIRECT) was not performed because no traffic test was run.
- Remaining blockers/required owner permissions: explicit owner approval naming each state-changing router stage B–E (and any later firewall/VPN activation or traffic test separately, with Samsung SM-A500F preflight). The general `работу на роутере разрешаю` line was not treated as a named per-stage operation approval under `AGENTS.md` §6.
- Owner acceptance is still required; independent audit has not been performed; Phase 6 remains **NOT ACCEPTED**.
