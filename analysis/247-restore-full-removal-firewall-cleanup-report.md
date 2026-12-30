# Task 247 — Restore Full-Removal Firewall Admission Cleanup

Date: 2026-12-30. Branch: `work`. Baseline: `a1d5ac69639a7c1b48650301eb426c3cf35678f4`. Implementation commit: `17384d468a1a39d0fb34a4fcc3abee40eef29af9`. This report covers the narrow Task 247 correction. It did not change `main`, `AGENTS.md`, `tools/build-test.sh` or product payload source.

## 1. Task 246 deviation and correction

`analysis/71-lifecycle-scripts-spec.md` §7.6 step 9 requires confirmed full removal to remove the owned include/firewall admission effect where present, reload the native firewall and verify that the exact owned admission rule is absent.

Task 246 deviated from this requirement:

- installation, ordinary removal and full removal never reloaded firewall4;
- removal refused with exit 8 when the owned admission rule was present;
- removing `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` without a reload left an already-loaded `vpnmanager:tproxy-input` rule active.

Task 247 restores §7.6 step 9 for `tools/test-remove.sh --all --confirm-delete-data` only. It does not add firewall activation to installation or ordinary removal and does not redesign ownership, data cleanup or cron behavior.

The corrected behavior is:

- full removal accepts a present owned admission rule and proceeds after the existing preflight checks;
- it still fails closed before destructive mutation if admission inspection is UNKNOWN;
- the owned include is removed through the existing manifest-payload or fixed-allowlist ownership rules;
- native reload runs when the include was present before removal or the owned admission rule is present (or becomes present during cleanup);
- after reload, exact rule absence must be proven; PRESENT or UNKNOWN fails with exit 8 and no success message;
- if include and admission rule are already absent, the script proves that state with the existing inspection and skips reload;
- installer and ordinary removal keep Task 246 behavior: no firewall reload; ordinary removal still requires the admission rule absent and preserves data.

No direct nft deletion is used. `/var/run/fw4.state` is not edited or deleted. Firewall UCI configuration is not changed.

## 2. Exact full-removal operation ordering

For a valid manifest, confirmed `--all --confirm-delete-data` runs in this order:

1. Preflight: manifest validation/consistency, ownership, APK, rc.d, crontab, process/lock readiness, Policy Manager residual inspection, and read-only admission tri-state preflight. Include presence is recorded before mutation. UNKNOWN admission state refuses here.
2. Plan and confirmation; write manifest `status = "removing"`.
3. Stop only through the verified Test Build init/procd path; verify `vpnmand`/Xray inactive and lock free; recheck policy residuals.
4. Delete planned payload files, including the owned firewall include, while deferring the manifest helper for recovery updates.
5. Verify the owned include is gone. If it remains, fail with exit 8 and skip reload.
6. Decide reload from recorded include/admission state. If neither was present, inspect admission now and continue only if it is proven absent; if PRESENT now, reload; if UNKNOWN, fail.
7. Reload the native firewall when needed: `/etc/init.d/firewall reload` in the isolated test root; on OpenWrt `fw4 check` then `fw4 reload`.
8. Inspect the exact `vpnmanager:tproxy-input` rule after reload. Accept only proven ABSENT.
9. Delete known data/staging files and empty directories, remove exact owned cron lines, record `partial-remove` before finalization, delete the deferred helper, remove empty created directories, delete the manifest last and remove `/etc/vpnmanager-test` with `rmdir` only if empty.
10. Report success only after all checks pass.

The missing/unusable/inconsistent-manifest `--all` path uses the same firewall cleanup after fixed-allowlist payload deletion. It preserves the unusable manifest byte-for-byte on incomplete cleanup. The manifest helper is retained until finalization so valid-manifest failures can still record `partial-remove`.

## 3. Failure and retry behavior

- **Reload command missing/unavailable:** exit 8, no success message; valid manifest remains marked `partial-remove`, helper and user data remain; retry continues when the command is restored.
- **Reload returns failure:** exit 8, no success message; manifest `partial-remove`, helper and user data remain; the active admission effect remains for retry.
- **Reload succeeds but post-reload inspection is UNKNOWN or PRESENT:** exit 8, no success message; manifest `partial-remove` and helper remain; user data remains because firewall cleanup runs before data deletion.
- **Retry with active admission rule after include removal:** preflight sees the active rule, include is already absent, reload is attempted again, and completion requires proven absence.
- **Retry after successful reload but failed inspection:** script re-inspects current state; if admitted absence is proven and include is absent, no reload is needed; if the rule is present, it reloads again.
- **No new persistent state:** retry uses the existing manifest and native live firewall inspection; no retry database or framework was added.

## 4. Tests and evidence

Host suite command (WSL2 Ubuntu, repo `/home/user/work/vpn-manager-openwrt`):

```sh
VPNM_TEST_JSONFILTER=/home/user/bin/jsonfilter VPNM_TEST_SHELL=dash \
  sh tools/test-lifecycle.sh
```

Result: `RESULT pass=336 fail=0 blocked=0`. The suite ran with the existing isolated root and command stubs. `sh -n` passed for changed shell files; `git diff --check` passed. `shellcheck` is not installed in the approved WSL environment and was not run.

Focused regression coverage added to `tools/test-lifecycle.sh`:

1. Include present, admission absent: include removed, native reload once, reload observes include already absent, post-check proves absence.
2. Admission active (simulated marker cleared only by reload): reload runs, clears the simulated rule, post-check proves absence.
3. Include and admission rule already absent: no reload; clean inspection message; cleanup succeeds.
4. Reload command unavailable: exit 8, no success output, manifest `partial-remove`, helper and data preserved; retry after restoration completes.
5. Reload returns failure: exit 8, no success output, manifest `partial-remove`, helper/data preserved, include removed before reload attempt.
6. Reload succeeds but post-reload inspection is UNKNOWN: exit 8, no success output, manifest `partial-remove`, helper/data preserved.
7. Retry after failed reload with active admission rule: successful reload once, include absent at reload, rule cleared, cleanup completes.
8. Installation: firewall reload stub is never invoked (main install check and focused firewall cases).
9. Ordinary removal: firewall reload stub is never invoked; ordinary removal still refuses an active admission rule and preserves data.
10. Unrelated firewall rules/shared configuration: a foreign include, shared `/etc/config/firewall`, `/var/run/fw4.state` hashes remain unchanged; nft stub log shows only read-only list inspection queries.

The suite also exercises the missing/unusable-manifest full-removal path with the owned include present; it completes with reload and cleanup. Test 6 also checks that a later retry with inspection available and state proven clean does not perform an extra reload. Existing lifecycle checks continue to cover ownership, symlinks, APK, confirmation, data preservation, unknown content and cron behavior.

Limitations: these are host stubs with an isolated root. They prove script ordering and exit behavior only; they do not prove actual OpenWrt firewall4 reload behavior, netlink/nftables inspection, or target recovery. No router hardware test was run.

### Build evidence

No ARM64 Test Build rebuild was performed in Task 247. The Task 247 changes affect only `tools/test-remove.sh`, `tools/test-lifecycle.sh` and documentation. Payload source, the 17-file payload layout, `tools/build-test.sh` and `tools/test-install.sh` are unchanged from baseline `a1d5ac6`; the previous Task 246 ARM64 build evidence remains applicable to payload content.

## 5. Files changed

- `tools/test-remove.sh` — full-removal native firewall reload, post-reload exact-rule verification, tri-state failure handling, retry-safe ordering and updated log messages.
- `tools/test-lifecycle.sh` — dynamic firewall reload/admission stubs and focused Task 247 regression scenarios.
- `analysis/71-lifecycle-scripts-spec.md` — appended Task 247 implementation note; §7.6 normative text was not rewritten.
- `ROADMAP.md` — Task 247 status entry.
- `analysis/247-restore-full-removal-firewall-cleanup-report.md` — this report (follow-up documentation commit on `work`).

`tools/lib/common.sh`, `tools/test-install.sh`, `AGENTS.md`, `tools/build-test.sh` and Go/product payload source were not changed.

## 6. Router operations

No router operation was performed in this task. No files were transferred to the router; no SSH command was issued for task changes; no Stage B–E operation was executed. No firewall reload/restart on the router, service activation, VPN activation, interception, reboot, UCI/firewall configuration change, routing/DNS/conntrack change or traffic test was performed. Stage B–E remain not executed and require separate explicit owner permission naming each state-changing operation.

## 7. Status

**Implemented: yes. Host-tested: yes. Built in Task 247: no (not needed; payload unchanged). Independently audited: no. Hardware-tested in Task 247: no. Owner-accepted: no. Phase 6: NOT ACCEPTED.**
