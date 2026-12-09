# E-05 C-1 execution task (procd lifecycle of `vpnmand`)

**Prepared:** 2026-12-08, Task 93, readiness assessment only.
**Status:** ready to be scheduled, not authorized. Every router action below needs the
owner approvals in §11.
**Base for this document:** `8d9e0ce2b50b17e6b4874abe6000f17168c2eb3c` (`main` after the
Task 92 merge).

**Status of this document (2026-12-09, Task 103):** the acceptance criteria of §1
and the T3 steps of §7 are superseded by the owner-approved evidence rules
recorded in `analysis/103-e05-completion-report.md` §2: the primary respawn
evidence is `ubus instance.respawn` (semantics verified for the target procd
`2026.03.13~58eb263d`), the timing limit is `Δ_submit ≤ 7 s` with the Task 102
interval, and `logread` is diagnostic only. The
`/proc/<pid>/task/<tid>/children` step cannot be satisfied on this firmware
(built without `CONFIG_PROC_CHILDREN`); parentage is proven by field 4 of
`/proc/<pid>/stat`. The text below is kept unchanged as the history of the
original C-1 statement.

This document is a task statement for one future run. It does not repeat the full E-05
plan; §references point at `analysis/80-e05-target-integration-test-plan.md`, which stays
normative. Where the two differ, `analysis/80` wins.

## 1. Goal and acceptance criteria

C-1 proves one claim only: **procd supervises only `vpnmand`** — it starts, stops,
restarts and respawns the daemon, and it neither starts nor restarts Xray. The owner
approved the split approach on 08.12.2026 (`analysis/80` §16.1): C-1 and C-2 are
separate stages, and C-3 is deferred until the product launch path exists. The product
path `procd → vpnmand → Xray` therefore stays **BLOCKED (B-2)** and C-3 is not
attempted.

A C-1 PASS requires all of the following, each with recorded output:

1. `ubus call service list '{"name":"vpnmanager"}'` shows exactly one instance with the
   approved command line, and `ubus call service list` shows no Xray service object.
2. `ps` and `/proc/<vpnmand_pid>/task/<tid>/children` show no `xray` process anywhere as
   a child of `vpnmand`, before and after a forced kill.
3. `/etc/init.d/vpnmanager start`, `status`, `running`, `stop`, `start` and `restart`
   behave as in `analysis/71` §4: one instance, stop within `term_timeout 20`, exit 0.
4. `kill -KILL <vpnmand_pid>` is followed by a procd respawn within 5 s, still exactly one
   instance, still no Xray child.
5. Cleanup (§9) leaves the pre-existing state byte-identical and removes only what this
   window created.

Anything not observed is reported as unverified. A failed or partial run is not retried in
the same window (`analysis/80` §12).

## 2. Source, artifacts and why they are still valid

Test artifacts were frozen from source `3fde361379b5441a7c6ee93851af3f66785c22f9` in
Task 89 and re-hashed on the device in Task 90. Task 92 changed only `tools/test-install.sh`
and `tools/test-lifecycle.sh`; `git diff 3fde361 8d9e0ce -- cmd internal files luci go.mod
go.sum Makefile packaging` is empty, so the frozen binaries still correspond to the
product source in current `main`. The frozen `BUILD` keeps `SOURCE_COMMIT=3fde361…`; that
commit remains the tested source identity for the artifacts, and `8d9e0ce` is the
repository revision the installer and the plan are taken from. Do not rebuild, relabel or
"update" the bundle.

| Artifact | Bytes | SHA-256 |
| --- | ---: | --- |
| `vpnmand` | 3 473 568 | `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6` |
| `vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |
| `xray` | 30 015 648 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `etc/init.d/vpnmanager` | 1 473 | `ab0ca091f1dbc3a8ca808c0150887a9d77c68edab56b22f7f483f9eaba76e788` |
| `lib/upgrade/keep.d/vpnmanager` | 92 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `usr/share/vpnmanager/defaults/settings.json` | 339 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 2 868 | `55963fe95531b01c3cc835930068b260009a97022061188ae21cc0f09a5e9c56` |
| `usr/share/luci/menu.d/luci-app-vpnmanager.json` | 204 | `9048da0f0ed4353b95aa6d3e4c8da303aaff41a0de549b4868b941dd4610877c` |
| `usr/share/ucode/luci/controller/vpnmanager.uc` | 1 276 | `eaebadd24e550da467a19a94c491d2a43446d0210f1cd872abeca04154b1082d` |
| `www/luci-static/resources/view/vpnmanager/overview.js` | 1 996 | `a4f800a538d95a400b9f9490d9bcbfa279af4d1ef9482262b58e00f2357650ce` |
| `BUILD` | 171 | `21b9eccd172e498e2fa4bc3bf920bd69cbd65afcd7130c770c15a9812fe93017` |
| `install-manifest.txt` | 1 456 | `8a2da2f5d04c34b4bf25b99bcb6c40dcaf9f8eb8ab7320a975a1c6ad4d26196f` |

`/tmp` is `tmpfs`: the Task 90 bundle at `/tmp/e05-pf03-3fde361` survives only until a
reboot. Re-hash it at window start; if it is absent or a digest differs, transfer the
frozen bundle again (tar over the approved SSH path, new empty directory) and repeat
PF-03. A digest mismatch stops the window; it is never "repaired" by rebuilding.

## 3. Target and environment

- Xiaomi Mi Router AX3000T (`xiaomi,mi-router-ax3000t`), OpenWrt 25.12.6
  (`r33311-981c978eff`), kernel 6.12.112, `mediatek/filogic`,
  `aarch64_cortex-a53`, squashfs + overlay, ~54 MB free overlay, ~116 MB free `/tmp`.
- Approved access only: SSH alias `ax3000t`, key-only, root; management over LAN
  `192.168.1.1:22` and `[fd0a:9818:c7b2::1]:22`. Confirmed by the owner: the SSH path
  does not depend on the engine under test (B-8).
- Expected current state (Task 88/90): no `xray`, no `vpnmand`, no lock, no
  `/etc/vpnmanager{,-test}`, no `vpnmanager` service, no `/etc/config/vpnmanager`, one
  `inet fw4` table, default route over `pppoe-wan`, no tunnels.
- `scp` is unavailable on the device; the tar-over-ssh stream is the only transfer path.

## 4. Permitted and prohibited operations

Permitted, each only inside the approved window: SSH as above; read-only captures;
`tools/test-install.sh` from `8d9e0ce` with the verified bundle; `/etc/init.d/vpnmanager
start|stop|restart|status|running|reload`; one `kill -KILL` of the identified `vpnmand`
PID, shared by O-07 Run 1 and the respawn part of O-08; `tools/test-remove.sh` in ordinary
mode; removal of exact files this window created, matched against the recorded inventory;
WSL2 monitor start/stop if PF-08 is used.

Prohibited: any C-2 protocol or harness scenario (no `xray` launched by the harness, no
SOCKS tests); any C-3 claim; `test-remove.sh --all`; APK install/remove/upgrade; UCI writes;
`nft`/`fw4`, `ip rule`, `ip route`, `fwmark`, DNS/dnsmasq, interface or IPv6 changes;
`/etc/config/vpnmanager`; creating an Xray init script, rc.d link or cron entry; starting,
stopping or killing a foreign Xray; acquiring the Xray lock manually; reboot; package
operations; rebuild or modification of the frozen artifacts; editing the plan.

## 5. Preflight and abort conditions

Run, in order, and store verbatim output in `baseline/` outside the repository:

1. **PF-01 twice, a short interval apart.** Identity (`boot_id`, `uptime`, `free`,
   `df -h /tmp /overlay`, `uname -a`, `netstat -ltnup`), complete `nft list ruleset`,
   `ip -details addr show`, `ip rule show`, `ip route show table all`,
   `/etc/resolv.conf`, `ubus call network.interface dump`, `ubus call service list`,
   `ls -l /etc/init.d /etc/rc.d`, the four shared paths with per-file SHA-256,
   `ps`, `/proc/*/comm` and `/proc/*/exe` scan, lock and PID files.
2. **PF-02** tool inventory, including the BusyBox `flock` applet record.
3. **PF-03** every digest in §2 on the device.
4. **PF-05** network and service inventory: no `vpnmanager` instance, no `vpnmand`, no
   `xray`, lock free, `/usr/bin/xray` unowned, no active third-party VPN or tunnel,
   management path independent of the engine.
5. **PF-07/PF-08** WSL2 helper and monitor, if the window keeps the monitor precondition
   of `analysis/80` §11; record the address, the `monitor.status` and the payload digest.

Abort before any change if: any shared path is not absent as PF-01 expects; a foreign
`xray` appears or a lock is held; `/usr/bin/xray` is owned by another package; an
unexpected entry exists under a shared path; the bundle digest differs; the router has an
active VPN/tunnel or the SSH path depends on the engine; the baseline is structurally
unstable between the two PF-01 captures; any PF-03 value mismatches. During the window,
also abort on the stop conditions of `analysis/80` §6.2 (lost SSH, `boot_id` change, WAN
or DNS loss, unexpected process, unexplained file change).

## 6. Installation (PF-06 method A)

Method A is the selected method (`analysis/80` §16.2); a manual PF-06 copy is not an
alternative. The selection still does not authorize an installation: PF-06 runs only in
the approved window, under the owner approval in §11.

1. Confirm the bundle at `/tmp/e05-pf03-3fde361` (or its replacement) matches §2.
2. On the router, run `tools/test-install.sh` from the `8d9e0ce` checkout, with
   `VPNM_TEST_SRC` pointing at that directory. Expect exit 0, ten payload files at
   `0755`/`0644` with owner `0:0`, `/etc/vpnmanager-test/manifest.json` mode `0600` and
   `status: installed`, no `/etc/rc.d` link and no started service.
3. Record `manifest.json`, `build_sha256` and the installed path list.
4. Do not create `/etc/vpnmanager` manually: the daemon creates it from the packaged
   defaults on first start, and that creation is part of the expected result.

## 7. Test steps and expected observations

Run the scenarios in this order, one at a time, capturing evidence for each.

**T1 — E05-O-06, procd controls only `vpnmand`.** Before start, `ubus call service list`
must show no `vpnmanager` object. Then `/etc/init.d/vpnmanager start`; capture
`ubus call service list '{"name":"vpnmanager"}'`, `status`, `running`, `ps w`, and
`/proc/<vpnmand_pid>/task/<tid>/children` for every thread. Expect one instance whose
command contains `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json
-runtime-dir /tmp/vpnmanager -log-level info`; expect the children set to be **empty** —
Task 79 starts no Xray — and record the emptiness as the expected result, not a failure.

**T2 — E05-O-08, service lifecycle without a forced kill.** `/etc/init.d/vpnmanager
status`; `running`; measure `stop` duration (must be < 20 s, exit 0, no `vpnmand`, no lock
holder); `start`; `restart`; after each, confirm exactly one instance and one PID. T2
performs no kill: the respawn half of O-08 is observed once in T3, not a second time here.

**T3 — E05-O-07 (run 1) and the respawn half of O-08, one forced kill.** With the service
running after T2, capture a calm sample: `ps`, `/proc/<vpnmand_pid>/task/<tid>/children`
for every thread, and `ubus call service list '{"name":"vpnmanager"}'`; confirm no `xray`
process and no `xray` child. Then `kill -KILL` that identified PID **exactly once** and
sample the same commands every second for 60 s. Expect: a new `vpnmand` PID within 5 s,
exactly one `vpnmanager` instance at every sample, `logread` showing the procd respawn,
and no Xray process or Xray child at any sample. This single observation is the evidence
for O-07 Run 1 and for the respawn part of O-08; no second forced kill is performed
anywhere in the window, and O-07 Run 2 stays with C-2.

Supporting observations to record without adding scope: modes and existence of
`/tmp/vpnmanager`, `/tmp/vpnmanager/tx`, `/var/run/vpn-manager`, `/var/log/vpnmanager`;
the files the Bootstrap created under `/etc/vpnmanager` with mode and SHA-256;
`ls /etc/init.d`, `ls /etc/rc.d`, `crontab -l` and a read-only grep for an Xray launcher;
`find /etc -newer <marker>` after each scenario, to show no persistent Xray configuration.

Explicit non-claims: Xray lifecycle (C-2), the product path (C-3), protocol transport,
and any statement that the daemon "runs the VPN".

## 8. Evidence to collect

`baseline/` (PF-01 before and after, `nft-before.txt`/`nft-after.txt`, runtime and process
inventory, `README.txt` naming the layer-B fields); per-scenario directories with raw
command output, exit codes and timestamps; the ubus JSON samples; `ps` and children
samples; the `logread` windows; the installed manifest and its `build_sha256`; the list of
Bootstrap-created files with hashes; the removal log. Nothing in the evidence is edited or
normalized in place; comparisons are separate files.

## 9. Cleanup and verification

1. `/etc/init.d/vpnmanager stop`; wait up to 25 s; confirm no `vpnmand`, no lock holder, no
   Xray anywhere (a surviving Xray would be foreign and is reported, not killed).
2. `tools/test-remove.sh` in **ordinary** mode; expect exit 0, the ten payload files gone,
   `/etc/vpnmanager`, logs and runtime untouched by the remover.
3. Remove exactly the Bootstrap-created files recorded in §7 (`settings.json`,
   `last-good/…`, `backup/…` when present), each matched against the recorded inventory;
   remove `/etc/vpnmanager` only if it was absent in PF-01, was created by this run and is
   now empty. Never `rm -rf`, never a glob, never a pre-existing file.
4. Stop the WSL2 monitor/helpers if they were started.
5. Repeat PF-01 verbatim and run RB-04's two-layer comparison; re-hash every pre-existing
   file; confirm `boot_id` unchanged, no `vpnmand`, no lock holder, no test listener.
6. Write the recovery report (`RB-05`): every step's status, any residue, and an explicit
   `ok` / `incomplete:<steps>` verdict. Cleanup is verified by the re-capture, not by the
   remover's own message.

## 10. Known limitations to state in the result

- No Xray is started or stopped by the service, so a C-1 PASS says nothing about Xray.
- The daemon can stay up in diagnostic mode if the persistent or runtime storage fails; a
  `running` service is therefore not by itself evidence of readiness, and `ubus` state must
  be read too.
- `respawn 3600 5 5` means up to five restarts inside an hour, five seconds apart; a loop is
  a finding, not something to "wait out".
- The bundle lives on `tmpfs`, so PF-03 is repeated at the start of every window.

## 11. Owner approvals required before execution

1. The window itself: date, duration (≈45–60 min for C-1 with preflight and rollback) and
   the person able to restore access.
2. Permission to re-transfer the frozen bundle if `/tmp/e05-pf03-3fde361` is gone.
3. PF-06 method A installation (`tools/test-install.sh`) and the resulting `/etc/vpnmanager`
   bootstrap.
4. procd actions on `vpnmanager`: `start`, `stop`, `restart`, and the deliberate
   `kill -KILL` for the respawn observation.
5. Use of the WSL2 monitor/PF-07–PF-08 if the window keeps that precondition.
6. Removal with `tools/test-remove.sh` and the exact-path cleanup of the Bootstrap files.

Not covered by C-1 and needing their own decisions: C-2 (harness and protocol scenarios),
C-3 (product integration), B-9 work (reboot, autostart, package operations).
