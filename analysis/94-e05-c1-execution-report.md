# E-05 C-1 execution report (Task 94)

**Date:** 2026-12-08.
**Task:** 94 — merge Task 93, then execute the approved E-05 C-1 target test
(procd lifecycle of `vpnmand`) on the Xiaomi AX3000T.
**Branch:** `task-94-e05-c1-execution`.
**Base:** `b50025abc68fe20e873eae1b284ee60261c23cd3` (`main` after the Task 93 merge).
**Normative sources used:** `analysis/80-e05-target-integration-test-plan.md`
(Revision 8) and `analysis/93-e05-c1-execution-task.md`.

**Task 103 note (2026-12-09):** this report is the Task 94 record and keeps its
`NOT VERIFIED` classification. C-1 was re-observed in Task 103 with the
owner-approved `ubus instance.respawn` evidence and the approved 7 s `Δ_submit`
criterion, and is closed there (`analysis/103-e05-completion-report.md` §2); the
B-2 limitation recorded below is also closed by Task 103.

**Status:** executed, **not accepted**. Four of the five C-1 acceptance criteria are
PASS on direct evidence; the respawn criterion is **NOT VERIFIED**
(`analysis/95-e05-audit-reconciliation.md` §2).
**Result:** C-1 executed once, in one window. Rollback is complete and the layer-A
network state is identical to the pre-test baseline. The five-criterion acceptance
claim of revision 1 is superseded by §7.3: the normative `logread` record of the procd
respawn does not exist, and the measured 5.00 s delay sits on the configured 5 s bound
rather than inside it. One normative-tooling defect was found in rollback and is
recorded in §10. C-2 and C-3 were not run and no Xray process was ever started.

Status vocabulary follows `AGENTS.md` §7: a PASS below means *observed on the target
router in this window* with the output quoted; nothing here is inferred.

## 1. Task 93 merge

| Item | Value |
| --- | --- |
| Source branch | `task-93-e05-c1-readiness` at `3dee060614ed6043fbb844829ef965603d29cc1a` (accepted HEAD) |
| Target before merge | `main` = origin/main = `8d9e0ce2b50b17e6b4874abe6000f17168c2eb3c` |
| Merge commit | `b50025abc68fe20e873eae1b284ee60261c23cd3` |
| Parents | `8d9e0ce2b50b…` (first) and `3dee060614ed…` (second), `--no-ff` |
| Pushed | `8d9e0ce..b50025a  main -> main`; local `main` = `origin/main` |
| Changed files | `analysis/00-README.md`, `analysis/80-e05-target-integration-test-plan.md`, `analysis/93-e05-c1-execution-task.md` (new) — documentation only |
| `git diff --check` | clean (exit 0) |
| `git diff --stat task-93-e05-c1-readiness main` | empty: the merge content equals the accepted branch |
| Task 93 branch | not deleted |
| Untracked `task77-documentation-corrections.patch` | preserved untouched |

`main` had not advanced unexpectedly, `main` was a direct ancestor of the Task 93
branch, and the branch carried only the six reviewed documentation commits.

## 2. Task 94 branch

Created from the updated `main` as `task-94-e05-c1-execution` at
`b50025abc68fe20e873eae1b284ee60261c23cd3`. All work and this report are in that
branch. Task 94 was not merged into `main` and no branch was deleted.

## 3. Target and window

- Xiaomi Mi Router AX3000T (`xiaomi,mi-router-ax3000t`), OpenWrt 25.12.6
  `r33311-981c978eff`, kernel 6.12.112, `mediatek/filogic`, `aarch64`.
- `boot_id` for the whole window: `31cbfd90-db27-4603-a4d3-a26342d1db37`. It is the
  same value Task 90 recorded, and it did not change during the window, so the router
  did not reboot and the `/tmp` bundle survived from Task 90.
- Uptime at window start: 13 days 20:45; SSH alias `ax3000t`, key-only, root, over
  `192.168.1.1:22` on `br-lan` — independent of the engine under test.
- Window activity: preflight `04:18:28Z`, `04:19:16Z`, `04:22:04Z`; installation
  `04:24:54Z`; T1 `04:26:02Z`; T2 `04:27:27Z`–`04:27:31Z`; T3 kill `04:28:55Z`,
  window end `04:29:54Z`; rollback `~04:38Z`; post capture `04:41:16Z`.
- No third-party VPN or tunnel: default route `via 95.55.24.1 dev pppoe-wan`,
  `ip rule` only the three default rules, no `tun`/`tap`/`wg` interface, and
  `openvpn`, `wireguard-tools`, `xray-core` and `vpnmanager` are not installed.

## 4. PF-03 — artifact identity: PASS

`/tmp/e05-pf03-3fde361` (the Task 90 transfer) was present and was re-verified, not
rebuilt or replaced. 12 files; every digest equals the pinned value in
`analysis/93` §2 and `analysis/90` §6:

| File | Bytes | SHA-256 (verified on device) |
| --- | ---: | --- |
| `root/usr/sbin/vpnmand` | 3 473 568 | `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6` |
| `root/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |
| `root/usr/bin/xray` | 30 015 648 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `root/etc/init.d/vpnmanager` | 1 473 | `ab0ca091f1dbc3a8ca808c0150887a9d77c68edab56b22f7f483f9eaba76e788` |
| `root/lib/upgrade/keep.d/vpnmanager` | 92 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `root/usr/share/vpnmanager/defaults/settings.json` | 339 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 2 868 | `55963fe95531b01c3cc835930068b260009a97022061188ae21cc0f09a5e9c56` |
| `root/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 204 | `9048da0f0ed4353b95aa6d3e4c8da303aaff41a0de549b4868b941dd4610877c` |
| `root/usr/share/ucode/luci/controller/vpnmanager.uc` | 1 276 | `eaebadd24e550da467a19a94c491d2a43446d0210f1cd872abeca04154b1082d` |
| `root/www/luci-static/resources/view/vpnmanager/overview.js` | 1 996 | `a4f800a538d95a400b9f9490d9bcbfa279af4d1ef9482262b58e00f2357650ce` |
| `BUILD` | 171 | `21b9eccd172e498e2fa4bc3bf920bd69cbd65afcd7130c770c15a9812fe93017` |
| `install-manifest.txt` | 1 456 | `8a2da2f5d04c34b4bf25b99bcb6c40dcaf9f8eb8ab7320a975a1c6ad4d26196f` |

`BUILD` names `BUILD_ID=e05-3fde361-r1`, `VERSION=0.2.0-lifecycle`,
`SOURCE_COMMIT=3fde361379b5441a7c6ee93851af3f66785c22f9`. The bundle was not
transferred again and no additional approval was needed.

## 5. Preflight — PF-01, PF-02, PF-04, PF-05

PF-01 was captured **three** times (`04:18:28Z`, `04:19:16Z`, `04:22:04Z`), because the
first two differed in one field that §13.1 does not name; a third capture isolated it
(§10, D-2).

| Check | Observed | Verdict |
| --- | --- | --- |
| Identity | `aarch64`, OpenWrt 25.12.6 `r33311-981c978eff`, model AX3000T, `boot_id` stable across all captures | PASS |
| Shared paths | `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager`, `/etc/vpnmanager`, `/etc/vpnmanager-test` all **ABSENT**; `/etc/config/vpnmanager` absent | PASS |
| Engine state | no `xray` process, no `vpnmand` process (`/proc/*/comm` scan), no held lock, no test listener in 18443–18449 / 10801–10807 | PASS |
| Service state | `ubus call service list '{"name":"vpnmanager"}'` → `{}`; no `vpnmanager` init script, no `/etc/rc.d` link | PASS |
| Packages | `apk info -W /usr/bin/xray` → "Could not find owner package" (unowned); `xray-core`, `vpnmanager`, `openvpn`, `wireguard-tools` not installed | PASS |
| Network | `nft list ruleset` one `inet fw4` set; default route via `pppoe-wan`; `ip rule` default only; resolver `127.0.0.1` + `::1`; 27 listening sockets (dnsmasq 53, dropbear 22, uhttpd 80/443) | PASS |
| Resources | `MemAvailable` ≈ 84.8 MB; `/tmp` 81.3 MB free; overlay 54.4 MB free — all far above the §6.2 bounds (32 MB / 8 MB) | PASS |
| Connectivity | `ping -c 3 1.1.1.1` 0 % loss; `nslookup openwrt.org 127.0.0.1` rc 0; HTTPS 204 | PASS |
| PF-02 tools | `curl`, `sha256sum`, `jsonfilter`, `hexdump`, `find`, `netstat`, `timeout`, `setsid`, `flock`, `pidof`, `apk` present. **`stat` and `diff` are absent** (see §10) | PASS (recorded) |

Baseline stability: across the three pre-captures, `resolv.conf`, `/etc/init.d`,
`/etc/rc.d`, `ip rule`, default route, `uname` and `boot_id` were byte-identical, and
`nft`, `ip -details addr`, and `ip route show table all` were identical after
substituting only counter values and interface timers (§10, D-2).

## 6. PF-06 installation (Method A) — PASS

`tools/test-install.sh` and `tools/lib/common.sh` were taken from `8d9e0ce` as LF
blobs (`sha256 2fcf898e…` and `a6f974cc…`, 0 CR bytes) and transferred to
`/tmp/e05-c1-window/tools`, together with the frozen `vpmtestctl` copied to
`/tmp/e05-c1-window/vpmtestctl` (`192ce0f6…`, mode 0755) and used through
`VPNM_TEST_HELPER`. Nothing was installed under `/tmp` except these test-owned paths.

- `--dry-run`: exit 0, ten allowlisted payloads listed with the manifest modes, no
  change on disk.
- Real run: **exit 0**, at `2026-12-08T04:24:54Z`.
- `/etc/vpnmanager-test/manifest.json`: mode **0600**, 2 790 bytes,
  `"status": "installed"`, `"build_id": "e05-3fde361-r1"`,
  `"build_sha256": "26e9999928f8f6bc6a83c93d63d6a1b487411e3a14672f18254b9231629ba7cf"`.
- Ten payload files installed `root:root`, executables `0755`, data `0644`, every
  SHA-256 equal to the manifest row.
- `created_dirs`: `/usr/libexec/vpnmanager`, `/usr/share/vpnmanager/defaults`,
  `/usr/share/vpnmanager`, `/www/luci-static/resources/view/vpnmanager`.
- No `/etc/rc.d` link was created; no service was started; `ubus` had no
  `vpnmanager` object immediately after installation.

## 7. C-1 test results

| Row | Scenario | Status |
| --- | --- | --- |
| E05-O-06 | procd controls only `vpnmand` | **PASS** |
| E05-O-08 | service lifecycle, start/status/running/stop/start/restart | **PASS** |
| E05-O-07 (Run 1) | forced `kill -KILL`, 60 s observation, no Xray | **PASS** |
| E05-O-08 (respawn half) | procd respawn after the forced kill | **NOT VERIFIED** — the normative `logread` attribution record is missing (§7.3, §10 D-3) |
| C-2 | `ProcessManager` harness lifecycle | NOT TESTED — out of scope |
| C-3 | product path `procd → vpnmand → Xray` | NOT TESTED — BLOCKED (B-2) |

### 7.1. T1 — E05-O-06, procd controls only `vpnmand`

- Before start: `ubus call service list '{"name":"vpnmanager"}'` → `{}`.
- `/etc/init.d/vpnmanager start` → exit 0 at `04:26:02Z`.
- After start, `ubus call service list '{"name":"vpnmanager"}'`:

```json
{"vpnmanager": {"instances": {"instance1": {
  "running": true, "pid": 14398,
  "command": ["/usr/sbin/vpnmand","-config","/etc/vpnmanager/settings.json",
              "-runtime-dir","/tmp/vpnmanager","-log-level","info"],
  "term_timeout": 20,
  "respawn": {"threshold": 3600, "timeout": 5, "retry": 5}}}}}
```

- Exactly **one** instance with the approved command line; `term_timeout 20`;
  `respawn 3600 5 5` — all as required.
- `/etc/init.d/vpnmanager status` → `running`, exit 0;
  `/etc/init.d/vpnmanager running` → exit 0.
- `ps w`: exactly one `vpnmand` with that argv (PID 14398).
- `/proc/14398/task/<tid>/children` for **all seven** threads → `[]` (empty, as
  expected in Task 79: `Component.Start` starts no Xray).
- No Xray service object: the full `ubus call service list` dump contains **zero**
  occurrences of `xray`. No Xray init script, no `/etc/rc.d` link, no cron entry, and
  `grep -l '/usr/bin/xray' /etc/init.d/* /etc/rc.local` found nothing.
- Bootstrap created exactly `/etc/vpnmanager/settings.json` (0600, 339 B,
  `a10ca2f9…`, equal to the packaged default), `/etc/vpnmanager/last-good/` (0700,
  empty) and `/etc/vpnmanager/backup/` (0700, empty).
- Runtime paths: `/tmp/vpnmanager` 0700, `/tmp/vpnmanager/tx` 0700,
  `/var/run/vpn-manager` 0700, `/var/log/vpnmanager` 0755, `xray.lock` 0600 (0 B);
  no `/tmp/vpnmanager/.xray-*.json`.
- Daemon log: `state=DISABLED_BY_USER ready=true`, `objects=13`.

### 7.2. T2 — E05-O-08, lifecycle without a forced kill

| Step | Measured |
| --- | --- |
| `status` | `running`, exit 0 |
| `running` | exit 0 |
| `stop` | **exit 0 in 1.08 s** (limit `term_timeout 20`); no `vpnmand`; `flock -n` on `xray.lock` → exit 0 (lock free) |
| after stop | `status` → `inactive` (exit 3), `running` → exit 1, as the init-script contract defines |
| `start` | exit 0 at `04:27:27Z`; one PID **14782**; `ubus` one instance `running: true` |
| `restart` | exit 0 at `04:27:31Z`; exactly one PID **14850** (new PID); `ubus` one instance `running: true` |

No `xray` process existed at any point in T2.

### 7.3. T3 — E05-O-07 Run 1 and the respawn half of E05-O-08

- Calm sample at `04:28:55Z`: PID 14850, `.children` empty for all seven threads,
  `ubus` one instance `running`, `pidof xray` empty.
- **Exactly one** deliberate `kill -KILL 14850` (return code 0) at `04:28:55Z`. No
  further kill was issued anywhere in the window.
- 60 one-second samples (`04:28:55Z`–`04:29:54Z`), each recording the `vpnmand` PID
  list, the count, the `ubus` instance PID and `pidof xray`:

| Samples | `vpnmand` count | PID | `ubus` PID | `xray` |
| --- | --- | --- | --- | --- |
| 0–4 | 0 | — | — | absent |
| 5–59 (55 samples) | **1** | **15153** | **15153** | absent |

- Respawn timing, measured from the kernel rather than the 1 s sampling:
  `/proc/15153/stat` field 22 = `119873848` ticks at `CLK_TCK=100` →
  **boot + 1198738.480 s**; the kill was issued immediately before the first sample at
  boot + 1198733.48 s. Respawn delay = **5.00 s**, and `/proc/15153/stat` field 4
  (`PPID`) = **1** — procd owns the respawned process.
- `logread` shows the new daemon starting at `04:29:01`: `daemon started in foreground
  daemon=vpnmand version=0.2.0-r3 … state=DISABLED_BY_USER ready=true`, `ubus`
  transport connected, `objects=13`. procd itself logs no respawn line on this
  firmware, so the respawn evidence is the PID change, `PPID=1`, the kernel start time
  and the daemon's own start record.
- No Xray process or Xray child appeared in **any** of the 60 samples.

**Classification against `analysis/93` §1 criterion 4** (`analysis/95` §2.4). Three of
its components are satisfied: one deliberate kill, exactly one instance at every sample,
and no Xray. The respawn itself is **NOT VERIFIED**: the plan names a `logread` record as
the attribution evidence, `logread -e procd` returned nothing, and the 5.00 s delay equals
the configured `respawn … timeout 5` instead of falling strictly inside it. `PPID=1` and
procd's own `ubus` instance state are consistent with a procd respawn and no capture
contradicts one, but neither is the artefact the criterion requires. No measurement is a
FAIL.
- Network stayed up during the observation: ping 0 % loss, DNS rc 0, HTTPS 204;
  `MemAvailable` ≈ 80 MB, `/tmp` 77.5 MB free.

## 8. Rollback and final state

1. `/etc/init.d/vpnmanager stop` → exit 0 in **0.06 s**; no `vpnmand`; lock free; no
   Xray.
2. `tools/test-remove.sh` (ordinary mode, never `--all`): the first attempt exited
   **3** without touching anything — "обязательная утилита не найдена: stat" (§10,
   D-1). Re-run through a faithful `stat -c '%u'` shim on the test-owned `/tmp` path:
   **exit 0**, the ten payload paths deleted, `/etc/vpnmanager-test/manifest.json` and
   its directory removed, `/etc/vpnmanager` deliberately preserved by the remover.
3. Exact-path removal of everything the window created, each matched against the
   recorded inventory: `/etc/vpnmanager/settings.json` (0600, `a10ca2f9…`),
   `last-good/`, `backup/`, `/etc/vpnmanager`; `/tmp/vpnmanager/runtime.json`
   (877 B), `tx/`, `/tmp/vpnmanager`; `/var/run/vpn-manager/xray.lock`,
   `/var/run/vpn-manager`; `/var/log/vpnmanager`; and the four installer-created empty
   directories. No `rm -rf`, no glob, no pre-existing file touched.
4. The window's own `/tmp` paths were removed after the evidence was copied off the
   device. `/tmp/e05-pf03-3fde361` is **pre-existing** (Task 90) and was preserved.
5. Post capture at `04:41:16Z`, compared as two layers against the pre-test baseline.

| Final state | Observed |
| --- | --- |
| `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager` | all absent |
| `vpnmand`, `xray` | none (`/proc` scan and `pidof`) |
| `vpnmanager` service | `ubus` → `{}` |
| payload paths (10) | all absent, including `/usr/sbin/vpnmand`, `/usr/bin/xray`, `/etc/init.d/vpnmanager`, `/lib/upgrade/keep.d/vpnmanager` |
| `boot_id` | unchanged `31cbfd90-…` |
| test ports | none in 18443–18449 / 10801–10807 |
| `/tmp` usage | 35.4 MB — the pre-window value |
| overlay usage | 196 KB vs 172 KB pre-test (§10, D-6) |

Layer A (structural) comparison of the post capture against pre-test `pre1`:

- `resolv.conf`, `/etc/init.d`, `/etc/rc.d`, `ip rule`, default route, `uname`,
  `boot_id`: **byte-identical**.
- `nft list ruleset`: identical after replacing only `counter packets N bytes M`
  values — every table, chain, hook, priority, policy, rule, comment and `# handle`
  unchanged.
- `ip -details addr show`: identical after substituting only interface timer values and
  `fdb_n_learned` (§10, D-2) — every interface, address, prefix, flag and bridge
  parameter unchanged.
- `ip route show table all`: identical after substituting only `expires` values.
- Connectivity after: ping 0 % loss, DNS rc 0, HTTPS 204.

Recovery verdict: **ok**. No stop condition from `analysis/80` §6.2 occurred.

## 9. What this result does and does not establish

- It establishes, for the exact scenarios recorded, that on this router procd owns one
  `vpnmand` instance with the approved argv and the approved `respawn 3600 5 5` /
  `term_timeout 20` policy; that start, stop, restart, status and running behave as
  `analysis/71` §4 requires; that `stop` completes far inside the 20 s limit; and that
  a forced `kill -KILL` is followed by exactly one new instance 5 s later with no
  second instance and no Xray. The procd **attribution** of that respawn is NOT
  VERIFIED (§7.3), so E05-O-08's respawn half is not a PASS.
- It does **not** establish anything about Xray: no Xray was started, stopped or
  observed in this window, because Task 79's `Component.Start` launches nothing.
- It does not establish the product path `procd → vpnmand → Xray` (C-3, BLOCKED on
  B-2), and it says nothing about `ProcessManager` start/refusal/stop (C-2, not run).
- A `running` service is not by itself evidence of readiness: the daemon reported
  `DISABLED_BY_USER`, and the diagnostic-mode caveat of `analysis/93` §10 still holds.

## 10. Deviations, findings and limitations

**D-1 — `tools/test-remove.sh` cannot run on this firmware as-is (finding).**
The remover's `require_cmd` list includes `stat`, and OpenWrt 25.12.6 on this device has
no `stat` binary or BusyBox applet (also recorded in `analysis/80` §5, B-6). The first
rollback attempt therefore exited 3 before any removal. To complete the mandatory
rollback without `--all`, without `rm -rf` and without editing the tool, a minimal
`stat` was supplied on a test-owned `/tmp` path implementing exactly the one form the
remover uses (`stat -c '%u' PATH`, from `ls -lnd`), failing closed on any other
invocation; the remover then ran unmodified, kept its ownership check, and exited 0.
This is a real defect of the Test Build tooling on this target and should be fixed
before another window depends on the remover.
**Fixed in Task 95 (`analysis/95` §3).** `tools/test-remove.sh` no longer requires
`stat`: it reads the managed-root owner through the platform-native `ls -lnd` in
`tools/lib/common.sh` `owner_uid`, still refuses when no numeric uid can be read, and
Task 96 made that lookup accept a value only from a command that exited successfully.
The `stat` shim used in this window was a workaround for this task only. It is **not**
evidence that the BusyBox `stat` applet exists on the target: `busybox stat` answers
"applet not found", and the temporary shim proves only that the remover works with a
`stat`-compatible tool on `PATH` — not native BusyBox compatibility.

**D-2 — one field outside the §13.1 allowlist moves in the baseline.**
§13.1 names `valid_lft`/`preferred_lft` as the only dynamic `ip -details addr show`
fields. Three consecutive pre-captures showed two further volatile numbers on the
bridge line — `gc_timer` (1.06 / 217.85 / 49.94) and `fdb_n_learned` (7 / 7 / 8) — and
nothing else; every interface, address, flag, `bridge_id` and configuration parameter
was identical. Neither value is a layer-A field under §13.1's own definition, and the
normalization used for the comparison substitutes only those named numeric values,
deleting no line and narrowing no range. This cannot mask an effect of installing a
test build, which touches none of it. It is recorded here rather than reclassified
silently, and it relaxed no C-1 criterion.

**D-3 — the respawn lands exactly on the 5 s bound.**
T3 measured **5.00 s** from the kill to the new process start. The criterion in
`analysis/93` T3 is "a new `vpnmand` PID within 5 s", and the approved instance policy
is `respawn … timeout 5`, so procd waits exactly 5 s before restarting; a delay
strictly below 5 s is not achievable under that policy. The observation matches the
configured behaviour and is reported at the boundary rather than as clearly inside it.

**D-4 — two normative documents are not in `main`.**
`analysis/88-e05-target-preflight.md` and `analysis/89-e05-artifact-readiness.md` still
exist only on `task-88-e05-preflight` and `task-89-e05-artifact-readiness` (as
`analysis/90` §1 already notes). They were read from those branches; the executable
procedure was taken from `analysis/80` Revision 8 and `analysis/93`, which are in
`main`.
**Resolved in Task 98:** `analysis/88`, `analysis/89` and this report are now in `main`.

**D-5 — `diff` is absent on the device.** All before/after comparisons were therefore
made on the host against raw, unmodified captures pulled from the router; no capture
was edited in place.

**D-6 — overlay metadata grew by 24 KB.** Overlay usage went from 172 KB to 196 KB
across the install/remove cycle. No payload file remains (`find /overlay/upper` matched
nothing named `*vpnman*`, `*xray*`, `*vpmtest*`), so this is directory metadata from
creating and deleting the payload tree. `df` usage figures are diagnostic-only under
§13.2 and exclude nothing.

**Observation (outside C-1, not a criterion).** The daemon logs some messages in
Russian — `ядро готово`, `подключение к ubus установлено`, `объекты зарегистрированы`
— which contradicts `AGENTS.md` §2 ("keep … log messages … in English"). This is
pre-existing Task 79 behaviour observed in `logread`, not something C-1 changed or
judges.

## 11. Evidence

Raw evidence is kept outside the repository, in
`C:/Users/user/AppData/Local/Temp/e05-c1-window/e05-c1-evidence/`:

| Directory | Contents |
| --- | --- |
| `pre1/`, `pre2/`, `pre3/` | three PF-01 captures: identity, resources, full `nft`, `ip` captures, resolver, `ubus` service and interface dumps, `/etc/init.d` and `/etc/rc.d`, runtime inventory with per-file SHA-256, process inventory, lock/PID files, package ownership, tool inventory, connectivity |
| `pf06/` | `dry-run.log`, `install.log`, `manifest.json`, `targets.txt`, `manifest-dir.txt`, `installed_at.txt` |
| `T1/` | `ubus-before.json`, `ubus-after-start.json`, `status.txt`, `running.txt`, `ps.txt`, `pid.txt`, `children.txt`, `services-full.json`, `start-at.txt`, `sampled-at.txt` |
| `T2/` | `status1.txt`, `running1.txt`, `stop-timing.txt`, `ubus-after-start2.json`, `restart.txt`, `ubus-after-restart.json` |
| `T3/` | `calm.txt`, `kill-at.txt`, `samples.txt` (60 samples), `timeline.txt`, `starttime.txt`, `logread.txt`, `logread-window.txt`, `ps-calm.txt` |
| `support/` | Xray service-object/launcher/init/cron checks, Bootstrap inventory with SHA-256, `/etc` diff against the window marker, runtime state, connectivity during the run, thread children |
| `rollback/` | `stop-timing.txt`, `remove.log` (first attempt), `remove2.log` (successful run), `targets-after.txt`, `cleanup.txt`, `final.txt` |
| `post/` | the post-rollback PF-01 capture, compared against `pre1/` |

The window scripts (`capture.sh`, the staged installer/remover and the `stat` shim)
are in the same directory tree. Nothing in the evidence was edited after capture.

The reconciliation of record is `analysis/95-e05-audit-reconciliation.md`. It re-derives
every classification in §7.3 from these captures, records the rollback fix of §10 D-1,
and supersedes the five-criterion acceptance statement of this report's revision 1.

## 12. Commands of record (short form)

```text
# merge
git checkout main && git merge --no-ff task-93-e05-c1-readiness
git push origin main
# branch
git checkout -b task-94-e05-c1-execution origin/main
# install (on router)
VPNM_TEST_SRC=/tmp/e05-pf03-3fde361 VPNM_TEST_HELPER=/tmp/e05-c1-window/vpmtestctl \
  sh /tmp/e05-c1-window/tools/test-install.sh
# service
/etc/init.d/vpnmanager start | status | running | stop | start | restart
kill -KILL <pid>        # exactly once
# rollback
/etc/init.d/vpnmanager stop
PATH=/tmp/e05-c1-window/bin:$PATH VPNM_TEST_HELPER=/tmp/e05-c1-window/vpmtestctl \
  sh /tmp/e05-c1-window/tools/test-remove.sh
```

## 13. Confirmation of scope boundaries

- C-2 was not run: no `vpmtestctl` scenario, no `serve`/`once`/`cycle`/`lockprobe`, no
  protocol or SOCKS test.
- C-3 was not attempted and is not claimed.
- **No `xray` process was started at any point.** The binary was installed as part of
  PF-06 and removed in rollback; it was never executed.
- `tools/test-remove.sh --all` was never used; no package was installed, removed or
  upgraded; no UCI, `nft`, `ip rule`/`ip route`, DNS or interface change was made; the
  router was not rebooted.
