# Task 249 — AX3000T Revalidation of L1/L2/L3 and Confirmed Full Removal

Date: 2026-12-30 (UTC). Branch: `work`. Baseline: `c98a5c06a13c81289dcd94f0b0bbd9ba0e407002` (Task 248 report commit). `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed. This task performed the authorized AX3000T validation of L1, L2 and L3, safe VPN/Xray shutdown, and the designated confirmed full-removal attempt. **Confirmed full removal was refused by the script; the router was not manually cleaned.**

## 1. Status and verdict

- **Implemented:** no product-source, lifecycle-script or test changes. Only this report and `ROADMAP.md` changed in the repository.
- **Host-tested:** no new host tests were run. Earlier Task 214/247 host evidence is historical and is not new Task 249 evidence.
- **Built:** existing Task 246 ARM64 Test Build artifact verified and reused; no rebuild was performed because the installed build was unchanged and no source changed.
- **Independently audited:** no.
- **Hardware-tested:** preflight, L1, L2, L3, Xray/VPN disable and VPN Manager procd stop passed on AX3000T. Confirmed full removal through `tools/test-remove.sh --all --confirm-delete-data` was attempted and refused with exit 4 before mutation; post-removal clean state was **not** achieved.
- **Owner-accepted:** no. Task 249 and Phase 6 remain **NOT ACCEPTED**.

**Verdict: NOT READY** — the required confirmed full removal could not be completed because the designated removal script refuses this AX3000T state on a parent-symlink check. Manual cleanup was not performed, as required for a script refusal.

## 2. Preflight (read-only)

Repository (WSL2 `/home/user/work/vpn-manager-openwrt`): `work` at `c98a5c06a13c81289dcd94f0b0bbd9ba0e407002`, `origin/work` same, clean tree before task edits; `main` `4ce3471c5468049f7b92ef388629e0520783b4af`. L1 and L2 fix commits are ancestors of the installed build source (`7fa71afd4d0f84a609416d5b2a317e80f56d9f0e` and `5c15cf6f161790b687c0c295f4b91499d4d2b080`).

Installed Test Build and payload:

| Check | Result |
|---|---|
| Manifest | `/etc/vpnmanager-test/manifest.json` only entry in directory, mode 0600; `vpmtestctl validate-manifest` rc 0; status `installed`; build `20261230T180640Z-b807b8d`; version `0.2.0-lifecycle` |
| Payload integrity | 17 of 17 files present, regular files, `0:0`, modes match manifest, all SHA-256 hashes match manifest; 0 payload symlinks |
| Service at start | `vpnmand` running under procd instance (`/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json`), state `DISABLED_BY_USER`, intent `disabled`; no Xray process/listener; no `inet vpnmanager` table; no lock contention |
| Admission state at start | Owned include `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` present (hash `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be`); exact `vpnmanager:tproxy-input` rule not loaded yet |
| Policy before reload | `mismatch=true`, `recovery_required=true`, detail `VM_ERR_CAPABILITY: policy.preflight: inet fw4 INPUT chain has a blocking or diverting rule before the VPN Manager admission rule (chain "input", rule index 2)`; expected because the include was not yet loaded into `fw4` |
| Flow Offload | API report software `disabled`, hardware `disabled`, warning `false`; both UCI options unset; 0 `flow_offloading`/`flowtable` lines in `/etc/config/firewall` |
| Management | SSH worked; `ubus call system board` rc 0; HTTP root rc 0; `/cgi-bin/luci/` returns an error for unauthenticated request (expected); dropbear/uhttpd/rpcd/crond running |
| Owned data at start | `/etc/vpnmanager` present with settings, profiles (2 built-ins only), no assignments, one owner-added subscription with 3 enabled servers in the registry, logs, runtime and lock files; `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager` present; no rc.d links; crontab 97 bytes with one owned logrotate line |
| Owner-added server | Server registry contained 3 enabled servers from the newly added subscription (VLESS+REALITY, VLESS+xhttp+TLS, Hysteria+TLS). The first enabled server (order 1) was used internally as the controlled PROXY server; its identifier and connection details are omitted. No other server was substituted |
| Samsung | Samsung SM-A500F connected by ADB; 13 Device Manager records; Samsung `online` and `follow`; all 12 other records present |

Shared baseline hashes: firewall `8facf17506c62bd19d537efaba50d9fd20a862688acf5158baac7191357cd06e`, network `bbe52b60917bbe17e23a0151e306220ba637fb38bf984e78566629ee17342ba4`, dhcp `024d98b73351eba780ca79bb4d85c3545d4b9366a82a841893b3139edf009744`, system `637af637795defc26d0febc4e7ac2bcf25e21b01154cab2ab90c094cc6203bba`, crontab `88059fb6015199718d3043e693877ab412d4be54fcfdbd3f445394831837e976`, `/var/run/fw4.state` `de9f2a4a36990da448772f8779d085842447a8ad0b00e2cbc3b01652d091eee6`.

## 3. L1 — owned admission rule and Policy Manager status

Commands on the running installed build:

- `fw4 check` → rc 0 (`Ruleset passes nftables check.`).
- `fw4 reload` → rc 0.
- Exact rule observed in `inet fw4 input`:
  `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`.
- Read-only `vpnmanager.policy.status` after reload: `mismatch=false`, `backend_mismatch=false`, `desired_applied_mismatch=false`, `recovery_required=false`, `details=[]`, `present=false`, `owned=false`, `generation=0`, `expected_generation=0`, `sync_state=inactive`, `synchronized=false` (inactive state, no VPN active), `reconcile_error=""`.
- `fw4 check` after reload → rc 0.

Result: **PASS**. The owned admission rule was not reported as a foreign fwmark conflict. After the authorized native reload and read-only reconciliation, Policy Manager reported a clean synchronized state (`mismatch=false`, `recovery_required=false`, empty details). `/etc/config/firewall` and `/var/run/fw4.state` hashes were unchanged.

## 4. Device safety (before every traffic scenario)

Before scenario 1 and again before scenario 2:

- Enumerated every Device Manager record: 13 records total (online and offline).
- Samsung SM-A500F present, `online`, mode `follow`.
- All 12 non-Samsung records set to `always_direct` through `vpnmanager.devices.set_mode` (12 changed before scenario 1; 0 changed before scenario 2).
- Re-read verification both times: `non_samsung_always_direct=12`, `non_samsung_not_always_direct=0`, Samsung online/follow. Discovery state `limited` (`bridge_fdb` optional tool absent; other sources ok).
- Traffic was generated only on Samsung SM-A500F through ADB (`curl`); no other client generated traffic. MAC addresses and household identifiers are omitted.

## 5. L2 — selective domain routing through TPROXY

Temporary product-managed profile: DIRECT rule for exact domain `api.ipify.org`, route order `direct,proxy`, `global_proxy=true`, `domain_strategy=IPIfNonMatch`; assigned to the selected owner-added server through `vpnmanager.profiles.assign`.

Enable (`vpnmanager.enable` with the selected server and temporary profile): operation `op-3` completed; Xray PID 23452; listener `tcp/udp :::18081`; policy generation 1 `capture` synchronized (`mismatch=false`, `recovery_required=false`, `listener_ready=true`); top-level state `STARTING` with reason `признаки S2–S6 в этапе 1 не наблюдаются (not_implemented)` (expected Phase 1 state), observability `ok`. Active configuration `/etc/vpnmanager/xray/config.json` extracts:

- Inbound sniffing: `{ "enabled": true, "destOverride": [ "http", "tls", "quic" ], "routeOnly": true }`
- `routing.domainStrategy`: `IPIfNonMatch`
- `routing.rules`: `[ { "domain": [ "full:api.ipify.org" ], "outboundTag": "direct" }, { "network": "tcp,udp", "balancerTag": "vpn" } ]`
- Access log path: `/var/log/vpnmanager/xray/access.log`.

Scenario 1 — matching domain (after repeated device safety):

- Samsung `curl https://api.ipify.org` returned a valid IP equal to the router WAN egress (values redacted).
- Xray access log: `from [LAN_IP_REDACTED] accepted tcp:[DST_IP_REDACTED]:443 [tproxy-in -> direct]`.
- Conntrack mark `536870912` (`0x20000000`) on the Samsung flow; original destination was preserved in the access log.
- Result: **PASS** (matching domain routed DIRECT, not via proxy).

Scenario 2 — unmatched destination (after repeated device safety):

- Samsung `curl https://ifconfig.me/ip` returned a valid IP different from the router WAN egress (values redacted).
- Xray access log: `from [LAN_IP_REDACTED] accepted tcp:[DST_IP_REDACTED]:443 [tproxy-in -> srv-[REDACTED]]`; the latest flow tag matched the selected owner-added server's outbound tag (checked internally).
- Conntrack mark `536870912` (`0x20000000`); original destination was preserved.
- Result: **PASS** (unmatched traffic used PROXY through the selected owner-added server).

Disable request (`vpnmanager.disable`) completed (`op-4`, state `completed`); Xray PID none; listener absent; policy synchronized and inactive, mismatch/recovery false.

## 6. L3 — strict `domainStrategy` validation

Invalid empty value:

- Submitted `vpnmanager.profiles.save` with `domain_strategy=""` and a non-restricted temporary profile shape.
- API response: `VM_ERR_VALIDATION: profiles.validate: unsupported domain_strategy: ""` (rejected, not defaulted).
- Before/after: `profiles.json` SHA-256 unchanged (`89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`), 2 profiles (built-ins only), `assignments.json` absent, no Xray process (`none` before and after), no listener, policy generation 0, `mismatch=false`, `recovery_required=false`, no new operation or configuration publication. Result: **PASS**.

Supported values:

- Saved temporary profiles with `domain_strategy` `AsIs`, `IPIfNonMatch` and `IPOnDemand`; all three were accepted and `profiles.get` returned the exact stored values without rewriting.
- Applied for inspection: `IPIfNonMatch` emitted `routing.domainStrategy=IPIfNonMatch` (L2 config); `AsIs` emitted `AsIs`; `IPOnDemand` emitted `IPOnDemand`. Each active configuration retained the exact TPROXY sniffing block; no DNS configuration was added or changed. Result: **PASS**.

## 7. VPN/Xray shutdown

- VPN disabled through the product API; final reported state `DISABLED_BY_USER`, reason `intent=disabled`, process `running=false`, PID 0; policy `present=true`, `synchronized=true`, `sync_state=synchronized`, `mismatch=false`, `recovery_required=false`, `listener_ready=false`, reason `MANUAL_STOP_DIRECT_FALLBACK`; no Xray process and no port 18081 listener.
- `/etc/init.d/vpnmanager stop` → rc 0; procd instance confirmed `running=false` and `pid` gone; `vpnmand` process terminated (checked after 0 wait cycles); 0 VPN Manager ubus objects; 0 listeners.
- Management after stop: SSH ok, `ubus call system board` rc 0, HTTP root rc 0, dropbear/uhttpd/rpcd/crond running. Result: **PASS**.
- Test Build manifest still valid (`installed`).

## 8. Confirmed full removal — refused before mutation

Transferred `tools/test-remove.sh` (SHA-256 `df425cd177215e619e9c98e521c8a033633385af84ca695b2b2bdbc9ae4ce18d`) and `tools/lib/common.sh` (SHA-256 `ad6b8782b1b349ff204cce33036d5c73ad47a482e5f872405faddd406bcfecab`) from repository HEAD to `/tmp/task249-run`; remote hashes matched. No script was edited.

- Read-only `sh tools/test-remove.sh --dry-run --all --confirm-delete-data` → **exit 4**, stderr:
  `vpnmanager-test: ERROR: symlink in a parent directory of data path: /var/log/vpnmanager/vpnmanager.log`
- Designated command `sh tools/test-remove.sh --all --confirm-delete-data` → **exit 4**, same error, before any mutation.
- No mutation occurred: manifest still valid `installed`; 17 payload files and manifest present; `/etc/vpnmanager`, logs, runtime and lock data present; owned firewall include present; admission rule count 1; crontab 97 bytes with one owned logrotate line; no `inet vpnmanager` table; no Xray/vpnmand process.

Root cause diagnosis (read-only): on this AX3000T, `/var` is a relative symlink (`/var -> tmp`; `readlink /var` returns `tmp`). `tools/lib/common.sh` `system_symlink_allowed` allows only the exact pair `/var:/tmp` (absolute target `/tmp`). Therefore `path_parents_safe /var/log/vpnmanager/vpnmanager.log` returns failure, while `/etc/vpnmanager/...` and `/tmp/vpnmanager/...` paths pass. The full-removal planner checks every existing data path before confirmation/status mutation and refuses on `/var/log/...`. This is a target-only defect in the lifecycle library symlink allowlist (host isolated-root tests used an absolute `/tmp` target); it is not fixed in this task because lifecycle-script changes are out of scope.

Consequences for full removal: no payload/data/cron/include removal occurred; the script did not reach its native `fw4 check`/`fw4 reload` or post-reload admission-absence verification. The owned include remains present and the `vpnmanager:tproxy-input` rule remains active from the authorized L1 reload. Manual deletion was not performed, per the task rule to stop without manual cleanup when the script refuses.

## 9. Final router state

- Test Build `20261230T180640Z-b807b8d` (`0.2.0-lifecycle`) remains installed; manifest valid `installed`; 17 payload files present; 0 rc.d links.
- `vpnmand` and `xray` are stopped (no process, no listener); VPN intent is disabled; no `inet vpnmanager` table, no owned ip rule/route; policy admission rule active (`1`) and owned include present; `/var/run/fw4.state` and `/etc/config/firewall` unchanged.
- Application data remains: `/etc/vpnmanager` (including the owner subscription and data), `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`; crontab 97 bytes with one owned logrotate line.
- Temporary validation changes remain in preserved application data because full removal did not run: temporary profiles, one server-to-profile assignment, and all 12 non-Samsung Device Manager records set to `always_direct` (Samsung remains `follow`). No traffic interception is active.
- Shared configuration hashes unchanged: firewall, network, dhcp, system, crontab (97-byte hash) and `fw4.state` as listed in §2. Flow Offload remained disabled/absent. No reboot, UCI, DNS, Flow Offload, conntrack, APK or manual nftables operation occurred.
- Management access intact: SSH ok, `ubus call system board` rc 0, HTTP root rc 0; management daemons running.
- Temporary artifacts removed: `/tmp/task249-run` deleted; temporary rpcd session destroyed; ADB server stopped.

## 10. Limitations and untested items

- Confirmed full removal, owned firewall include removal, native reload initiated by the removal script, post-reload admission absence proof, and clean post-removal state are **NOT hardware-tested** because the script refused before mutation.
- The blocking `path_parents_safe` relative-symlink defect is recorded; no code fix, script workaround or manual cleanup was attempted.
- L1/L2/L3 results are hardware evidence from this task only for the installed build `20261230T180640Z-b807b8d`; historical Task 214 results are not new evidence.
- No independent audit was performed; Task 249 and Phase 6 remain unaccepted.

## 11. Files changed

- `analysis/249-ax3000t-l1-l2-l3-revalidation-and-full-removal-report.md` — this report.
- `ROADMAP.md` — minimal Task 249 status paragraph.

No product source, lifecycle scripts, tests, `tools/build-test.sh`, `AGENTS.md`, backup archive or `main` were changed.
