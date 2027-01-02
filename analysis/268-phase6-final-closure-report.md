# Task 268 — Phase 6 Final Closure Report

Date: 2027-01-02
Branch: `work`
Status: implementation, host checks, ARM64 build and target hardware verification performed; independent audit recorded in §14.
**Conclusion: INCONCLUSIVE.** Required target tests that could not be completed are listed in §13. Owner acceptance of Task 268 and Phase 6 is NOT CLAIMED; Phase 6 remains NOT ACCEPTED.

## 1. Starting and ending repository state

- Starting `work`: `7814bd454665d72d98b615c460ededf446b69066` (clean WSL worktree `/home/user/work/vpn-manager-openwrt`). The Windows workspace checkout was stale and was left untouched.
- Implementation commit on `work`: `eddb8bfccedf960652b267a16a11e2ddf3877855` (`fix: warn before profile Apply and classify forbidden preview errors`).
- `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged).
- Starting `origin/work`: `7814bd454665d72d98b615c460ededf446b69066`.
- Report/ROADMAP commit and `origin/work` after push are recorded in §14/§15.

## 2. Changed files

| File | Reason |
|---|---|
| `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` | Added the exact approved D-56 pre-confirmation warning in the Routing Profiles Apply action; classified `VM_ERR_FORBIDDEN` separately from profile/rule validation in Preview error display (`previewErrorKind`/`previewValidationText`). No second Apply path, transaction or restart mechanism. |
| `tools/luci/check-routing-editor.js` | Focused regression tests for Apply Cancel/Confirm/exact D-56 warning and `VM_ERR_FORBIDDEN` classification. |
| `analysis/268-phase6-final-closure-report.md` | This report. |
| `ROADMAP.md` | Task 268 status entry. |

Historical reports and dispositions (Task 263/264/266/267) were not rewritten. `AGENTS.md`, `tools/build-test.sh`, `tools/test-install.sh` and `tools/test-remove.sh` were not modified.

## 3. Implementation and owner decisions

- D-56 Profiles Apply: `window.confirm` shows exactly `Изменения политики могут прервать установленные соединения: применение профиля маршрутизации перезапускает Xray с новой конфигурацией. Новые соединения после успешного применения используют новую политику. Текущая конфигурация сохраняется до успешной проверки новой конфигурации.` before the existing mutating Apply call. Cancel returns before any RPC; Confirm calls the existing Apply workflow once. Preview and ordinary editing show no restart warning.
- Task 267 Preview correction: `VM_ERR_FORBIDDEN` now reports `Доступ запрещён` and says Xray validation was not performed, instead of profile/rule validation. Profile validation, real Xray validation rejection, "Xray validation not executed" and internal/API failures remain distinct. Preview redaction, unsaved state and non-mutating behavior were unchanged.
- D-49: ownership contract preserved (`/usr/share/xray/ovpnmngr_<kind>_<id>.dat`, registry `/etc/vpnmanager/geodata.json`, no `/etc/vpnmanager/geodata`, explicit Builder Download, native Xray updater only). No code change was needed.
- D-54 unknown Flow Offload: implementation already refuses unknown/malformed state with `VM_ERR_CAPABILITY`; no code change was needed. VPN Manager never changed Flow Offload UCI.
- Scenario 290, LAN-to-LAN/router-originated exclusions and residual admission-rule cleanup used existing product APIs and mechanisms only.

## 4. Host verification

Focused checks on commit `eddb8bf` (WSL, temp Node copy):
- `check-routing-editor.js`, `check-config-candidate`, `check-datetime`, `check-devices`, `check-logs`, `check-profile-state`, `check-profiles-assign`, `check-rpc-contract`, `check-rpc-errors`, `check-ui-hygiene`: PASS.
- `go vet ./...`: clean.
- `go test -count=1 ./internal/api ./internal/engine ./internal/profiles ./internal/subscriptions ./internal/xray`: PASS.
- `git diff --check`: clean.
- No Go code changed in Task 268, so new race tests were not required; existing Go tests cover affected API/transaction paths.
- Host Xray runtime tests (`geodata_runtime_test.go`) require `XRAY_HOST_TEST_BIN` and `GEODATA_REAL_ASSETS_DIR`; they were not re-run here. Prior host evidence from Tasks 262/266/267 remains referenced only for host scope.

## 5. ARM64 Test Build and installation

- Build: `build/task268-test`, `tools/build-test.sh`, `GOOS=linux GOARCH=arm64`.
- Build ID: `20270102T135646Z-eddb8bf`.
- Source commit: `eddb8bfccedf960652b267a16a11e2ddf3877855`.
- Built manifest SHA-256: `64c1955fb300a122611a0463c6a56cab9596d075c35ee75e5eb63eeff17a3e5a`.
- Installed manifest: `/etc/vpnmanager-test/manifest.json`, `build_sha256=59a066d3d188931bc44516a5ab3fcdc8fdda5baaa89c57147a6fdca863777dd4`, `installed_at=2027-01-02T14:00:16Z`, validate-manifest rc 0.
- Payload hashes: `profiles.js e416b317...`, `vpnmand b8c73587...`, `xray 1d2987a9...`, owned include `93067419...`.
- Replacement used only `tools/test-remove.sh` (ordinary) then `tools/test-install.sh` after dry-runs; staging removed. Existing user data hashes were preserved by installation.
- Autostart stayed disabled: no `/etc/rc.d` link, installer did not start the service or activate interception.

## 6. Chrome verification on the installed build

Real Google Chrome `159.0.8154.113` against the installed target build (`task268-chrome-results.json`, `pass: true`, 0 console errors, 0 page errors, 0 failed requests):
- Builder Preview sent unsaved name/mode/rule values; displayed redacted generated Xray configuration; profile-validation failure classification passed; real `VM_ERR_FORBIDDEN` classification passed via restricted JSON model; Preview performed no save/apply/assign/remove/Xray start.
- Profiles Apply displayed the exact D-56 warning. Cancel produced 0 Apply RPCs and Default stayed active. Confirm produced exactly one `vpnmanager.profiles.apply` RPC with the expected revision, showed the actual committed result, and `T268 Apply Test` became active/applied. Xray restarted fully (PID 10846 → 10961), policy synchronized and listener ready.
- **NOT TESTED on target:** real Xray validation rejection through Chrome (making pinned v26.11.9 reject a product-valid profile needs binary fault injection that was not authorized). Host evidence from Tasks 266/267 applies only to host scope.

## 7. D-49 / Scenarios 284–286 — GeoData target lifecycle

Baseline: registry held only the two system URL-only datasets; `/usr/share/xray` empty; `/etc/vpnmanager/geodata` absent; Xray PID 10961, active profile `T268 Apply Test`, policy capture generation 8.

1. **Import (Builder UI):** canonical RoscomVPN `DEFAULT.JSON` imported; profile `RoscomVPN` saved with pending GeoData; active profile unchanged, Xray PID unchanged, no Apply.
2. **Explicit Builder Download (UI buttons):** both datasets downloaded through the GeoData tab Download action.
   - GeoIP `happ_geoip_2d35e1a2bc0d` → `/usr/share/xray/ovpnmngr_geoip_happ_geoip_2d35e1a2bc0d.dat`, 291936 bytes, SHA-256 `5414bcda3531fb4eac4083765ad836fba428735b9115ff818ee51bfaa439ac5d`.
   - GeoSite `happ_geosite_134a7189ff6f` → `/usr/share/xray/ovpnmngr_geosite_happ_geosite_134a7189ff6f.dat`, 68403 bytes, SHA-256 `e0677a9d8e8cda8190490edcb5045f23734cc27cba7de229d83bea7aa0fe429f`.
   - Registry entries recorded the exact approved RoscomVPN HTTPS source URLs; `/etc/vpnmanager/geodata` was not created. Download did not apply a profile, did not restart Xray (PID remained 10961), did not change the active profile or generate policy changes.
3. **Apply with real GeoData:** `RoscomVPN` Apply committed (op-9, P7_COMMIT, P6 `READY_LOCAL`, snapshot/config hashes recorded). Xray PID 10961 → 11159; active/applied profile `RoscomVPN`; policy capture generation 9 synchronized, listener ready. Generated `/etc/vpnmanager/xray/config.json` contained native `geodata` block: `cron: @every 24h`, `outbound: direct`, two HTTPS assets (owned files above) and 23 routing rules using `ext:ovpnmngr_...:category` references. Pinned Xray is `Xray 26.11.9 (linux/arm64)`; loader accepted the assets (readiness and traffic worked). Samsung checks under this profile: `api.ipify.org` returned the DIRECT egress hash and `ipinfo.io` returned the PROXY egress hash ([VPS_IP_REDACTED] egress, hash only).
4. **Measured target resources after Apply:** overlay 25820/58948 KiB used (30076 KiB free), RAM total 239024 KiB / available ~94140 KiB, vpnmand RSS 21060 kB. Access log and error log present under `/var/log/vpnmanager/xray/`; only cron entry was the existing vpnmanager logrotate job (no separate updater/scheduler). Native updater limits are as documented in the library (no immediate trigger, no checksum, no status API, no startup catch-up, no established-connection migration).
5. **Failure/recovery tests (target):**
   - Failed explicit Download (temporary dataset with a 404 URL) returned `VM_ERR_STORAGE: geodata.download: download failed with HTTP status 404`; no file was created in `/usr/share/xray`; temporary dataset removed.
   - Missing asset: geosite file moved aside; Apply refused pre-transaction with `VM_ERR_VALIDATION: ... geodata.reference: dataset is not available locally`. Xray PID 11159, active profile and policy generation 9 stayed unchanged. File restored (hash matched).
   - Corrupt asset: geosite file replaced with invalid bytes; Apply refused pre-transaction with `VM_ERR_VALIDATION: ... malformed geosite geodata: unsupported protobuf wire type`. Xray PID/policy unchanged. File restored (hash matched); re-Apply committed (op-10, generation 10) with Xray PID unchanged (no unnecessary restart).
6. **NOT TESTED on target (D-49):**
   - Controlled native updater run/reload (update duration, RSS/CPU during update, new connections after reload, interrupted update): the compiled `geodata.cron` is the fixed constant `@every 24h` with no supported runtime setting or immediate trigger. An accelerated interval would require changing the installed binary/config or running an ad-hoc Xray process, neither authorized; the 24h tick cannot be waited out safely. Reopenable only with an approved test mechanism.
   - Native updater failure/recovery and second-asset/partial replacement behavior: dependent on the native run above.
   - Low-memory/low-storage constrained emulation: not run; target values above are observational only and no thresholds were invented.
   - Stop/restart/missed-schedule startup behavior verified only from pinned source/documentation semantics (no startup run, no missed-tick catch-up); not executed as a target tick.

## 8. D-54 — unknown/malformed Flow Offload refusal

Task 267 target PASS evidence for enabled software/hardware refusal was reused because the implementation is unchanged.

Target unknown-state tests (malformed `/etc/config/firewall` line `option flow_offloading 'unterminated`, exact original bytes backed up first; no `fw4 reload` while malformed; VPN Manager did not alter the file):
- **Apply on active policy:** Apply returned transaction failure with `VM_ERR_CAPABILITY: policy.preflight: Flow Offload state is unknown (software=unknown hardware=unknown); TPROXY activation refused without changing Flow Offload: ... /etc/config/firewall line 119 flow_offloading: unterminated quoted UCI value`. Policy generation stayed 11; nft table, ip rules and table 1000 route hashes were unchanged; Xray PID 11159 stayed running; Flow Offload options stayed unset. Because the probe stayed unknown during P8, rollback verification also failed (`VM_ERR_POLICY_EMERGENCY`, degraded rollback, state `recovery_required`), consistent with fail-closed refusal without publishing new policy. After exact firewall restore (`sha256 8facf175...`), `uci changes firewall` empty, `fw4 check` rc 0 and `fw4 reload` rc 0 (only after restore), the sticky reconcile error was cleared by service stop/start plus explicit `vpnmanager.config.recover` (recovered true, policy synchronized, recovery_required false). This degraded-recovery behavior is recorded as an observed limitation of a mid-transaction capability loss.
- **Activation from stopped state:** service stopped (no Xray, no `inet vpnmanager` table, empty table 1000), malformed firewall injected, service started. Daemon entered diagnostic mode: no Xray process, no `inet vpnmanager` table, no ip rule/route change, policy inactive, transaction error `VM_ERR_CAPABILITY ... Flow Offload state is unknown ...` logged. Firewall was restored byte-for-byte, `uci changes firewall` empty, `fw4 check` rc 0, `fw4 reload` rc 0; Flow Offload options remained unset and no flowtable existed. VPN Manager never changed Flow Offload UCI.

## 9. Scenario 290 — subscription/server/no-server lifecycle

Private backups of settings, candidate/confirmed, profiles, devices, geodata, servers and subscriptions were taken before the test and restored after network setup; profiles.json hash stayed `7995060d...` throughout all subscription operations. Xray PID stayed empty throughout (intent disabled, no Xray, no restarts).

- Temporary file-source subscription fixture (two test VLESS entries, fake test UUIDs, not real credentials) added: accepted=2, servers=2, no Xray start.
- Pin server B (`set_override`), then update from changed source (one server): update completed; server set reduced 2 → 1; manual preference remapped to the remaining matching server ID (no dangling preference); no Xray start.
- Pin remaining server A, make source file unavailable, update: operation failed with `VM_ERR_INVALID_ARGUMENT: subscriptions.fetch: file is not available`; subscription state `failed`, `last_error=download failed`; server count stayed 1 with the same ID; manual preference stayed pinned (last-known-good servers and preference preserved).
- Remove temporary subscription: servers removed (0), selection mode returned to `auto`, manual_server_id null; profiles and rules preserved (profiles hash unchanged).
- Existing real subscription update attempt: covered by the fixture update path; the real subscription was not modified except for the final delete-last step, then exact backups were restored. No subscription URL, UUID or credential is reported.
- Delete last subscription (real `sub_78c32e5d` with `confirm:true`): succeeded; subscriptions empty, servers total 0, profiles/rules unchanged, manual preference cleared.
- No enabled server: `vpnmanager.enable` failed (`op-7`, `VM_ERR_CONFLICT: engine.enable: no enabled server is compatible with the active profile`); Xray stayed stopped (no PID), policy remained direct/inactive-capture none, no new policy publication.
- Add subscription after no-server state: servers=1, Xray still stopped, policy unchanged, intent remained disabled (no automatic start); temporary subscription removed.
- Autostart/autoupdate: `get_autoupdate` returned `enabled=false, interval_hours=24` before and after; settings.json hash matched baseline; no `/etc/rc.d` links; Test Build autostart remains disabled.
- Restart-causing operation warning: D-56 Profiles Apply warning verified in Chrome; overview enable/disable warning remains existing source behavior. Subscription update/remove and same-config Apply did not cause unnecessary Xray restarts.

## 10. LAN-to-LAN and router-originated exclusions

Traffic source for all tests: Samsung SM-A500F only (ADB). Destination devices were passive only.

- **Router-originated DIRECT probe (owner-authorized exception):** before the probe the Device Manager preflight enumerated all 15 records, set 14 other devices to `always_direct`, kept Samsung `follow`, read back and verified 14/14 plus desired policy count 14, policy capture synchronized/listener ready. One bounded HTTPS request from the router to `https://api.ipify.org/` returned HTTP 200 with DIRECT egress hash `c5336ae123487c4b`; Xray access log had 0 new entries (matches 0); no client TPROXY interception. Device modes were restored afterwards.
- **LAN-to-LAN:** fresh preflight (15 records, 14/14 others `always_direct`, Samsung `follow`, policy capture synchronized/listener ready). Discovery: 11 recorded LAN devices with an IP (Samsung excluded), 5 online; probing from Samsung found no open TCP listener among common/service ports (~65 ports tried). Delivery/exclusion evidence: Samsung → one online LAN peer ICMP echo 3/3 delivered (0% loss), 0 new Xray access entries, 0 conntrack interception marks; Samsung → LAN peer TCP port 65000 received immediate `Connection refused` (peer stack RST, 143 ms), 0 new Xray access entries, 0 conntrack entries; Samsung UDP to the same closed port produced 0 new Xray access entries, 0 conntrack entries. External control from Samsung (`ipinfo.io`) returned PROXY hash and +1 Xray access entry, proving interception was active during the test. Read-only check: `br_netfilter` sysctls absent, module count 0; LAN-to-LAN traffic is L2-switched and bypasses the `inet vpnmanager` prerouting chain. Device modes restored to 15/15 `follow`.
- **Limitation:** no pre-existing TCP/UDP listener was available on another LAN device, so application-layer listener delivery could not be demonstrated; network-layer delivery (ICMP echo reply and peer TCP RST) and TCP/UDP non-interception were demonstrated. Configuring another household device was outside scope.

## 11. Target state before/after and residual resources

| Item | Before tests (baseline) | Final |
|---|---|---|
| Service / processes | inactive; no vpnmand, no Xray | inactive; no vpnmand, no Xray |
| Policy/interception | no `inet vpnmanager` table; default ip rules; empty table 1000 | no `inet vpnmanager` table; default 3 ip rules; table 1000 empty |
| Admission rule | 1 loaded (Task 267 residual) | 0 loaded; owned include restored byte-for-byte `93067419...` without reload |
| Flow Offload | both UCI options unset; no flowtable | both unset; no flowtable |
| `/etc/rc.d` VPN links | none | none |
| `/usr/share/xray` | empty | empty; `/etc/vpnmanager/geodata` absent |
| `settings.json` | `262123e1...` | `262123e1...` (match) |
| `settings.candidate.json` | `6ca34b5d...` | `6ca34b5d...` (match) |
| `profiles.json` | `e8437911...` | `e8437911...` (match; only Restricted/Default remain, Default active) |
| `devices.json` | `9e9b6e49...` | `9e9b6e49...` (match; 15/15 follow) |
| `geodata.json` | `bf01dc01...` | `bf01dc01...` (match) |
| `servers.json` | `cb77cdb2...` | `cb77cdb2...` (match) |
| `subscriptions.json` | `0ac3e557...` | `0ac3e557...` (match) |
| `/etc/config/firewall` | `8facf175...` | `8facf175...` (match; `uci changes firewall` empty) |
| Owned include | `93067419...` | `93067419...` (match) |
| Test Build manifest | `20270102T135646Z-eddb8bf` | same installed build (`build_sha256=59a066d3...`) |
| `settings.confirmed.json` | `bc2b40dd...` | `985f1b1b...` (transaction snapshot marker regenerated by product Apply; not a user setting) |
| `audit.jsonl` | `5b262870...` | `fd803b5f...` (204 lines; test audit entries appended) |
| `xray/config.json` | `72cd7f58...` (Task 267 residual) | `1f1c23b5...` (RoscomVPN-compiled generated config preserved; references now-removed test datasets and will regenerate on next Apply; not deleted just for a hash match) |

Session was destroyed and temporary Windows/router test directories and private backups were removed. No router reboot, no Flow Offload UCI change by VPN Manager, no DNS change, no conntrack flush.

## 12. Per-requirement status (Task 268)

| Item | Implementation | Host-tested | Target hardware-tested | Status |
|---|---|---|---|---|
| D-56 Apply warning exact text before confirmation | Done | PASS | PASS (Chrome) | PASS |
| Cancel no RPC/mutation; Confirm one Apply call | Done | PASS | PASS (Chrome) | PASS |
| Candidate validation failure preserves running Xray/policy | Existing | PASS | PASS (missing/corrupt GeoData refusal; Xray PID/policy unchanged) | PASS |
| Successful Apply full restart + readiness + new policy for new connections | Existing | PASS | PASS (Chrome 10846→10961; RoscomVPN 10961→11159; policy synchronized; Samsung DIRECT/PROXY) | PASS |
| Start/readiness failure no success publication + rollback/fail-closed | Existing | PASS (Task 262) | NOT TESTED with a forced Xray start failure (missing/corrupt assets refused pre-transaction; D-54 unknown caused degraded rollback) | NOT TESTED (target) |
| `VM_ERR_FORBIDDEN` distinct classification | Done | PASS | PASS (Chrome via restricted model) | PASS |
| Preview non-mutating/redacted | Existing | PASS | PASS (Chrome) | PASS |
| Real Xray validation rejection in Chrome | Existing | PASS (host) | NOT TESTED (binary fault injection not authorized) | NOT TESTED (target) |
| D-49 explicit Download, files/registry, no silent Apply/restart | Existing | PASS | PASS | PASS |
| D-49 Apply with real GeoData; config/updater block; resource snapshot | Existing | PASS | PASS | PASS |
| D-49 native updater controlled run/reload + failure/recovery + low-resource + start/missed schedule | Existing | partial | NOT TESTED (fixed `@every 24h`, no supported accelerated trigger; no ad-hoc Xray) | NOT TESTED (target) |
| D-54 enabled software/hardware refusal | Existing | PASS | PASS (Task 267 reused) | PASS |
| D-54 unknown/malformed refusal, no policy/UCI/nft/ip mutation | Existing | PASS | PASS (Apply path and stopped activation path; recovery limitation recorded) | PASS |
| Scenario 290 update success/failure, pinned server cleanup, removals, delete last, no-server refusal, no auto-start, autostart/autoupdate | Existing | PASS | PASS | PASS |
| LAN-to-LAN bypass + delivery | Existing | PASS (namespace) | Peer ICMP/TCP-RST delivery + no interception for ICMP/TCP/UDP; no listener delivery possible | PASS with limitation (no listener available) |
| Router-originated DIRECT bypass (authorized exception) | Existing | PASS (namespace) | PASS (1 HTTPS probe, direct hash, 0 Xray entries) | PASS |
| Residual admission rule cleanup + restore | Done | n/a | PASS (admission 0, include hash restored) | PASS |
| Management access (SSH/LuCI/ubus) throughout | n/a | n/a | PASS (management plane never failed) | PASS |

## 13. Skipped / not tested with reasons

1. **D-49 native updater controlled target run and dependent reload/failure/recovery/low-resource/start-stop/missed-schedule tests:** fixed compiled `@every 24h` cron with no supported runtime override or immediate trigger; changing deployed binary/config or starting an ad-hoc Xray is not authorized; waiting 24h is not safe/reproducible. Blocks full D-49 closure.
2. **Chrome real target Xray validation rejection:** requires making pinned Xray reject a product-valid profile (binary fault injection) that was not authorized. Host evidence only.
3. **Target forced Xray start/readiness failure rollback:** would require injecting a binary/runtime fault after candidate validation; not authorized. Host evidence from Task 262 only.
4. **LAN-to-LAN application-layer listener delivery:** no other recorded LAN device (5 online, 11 with IP) had an available TCP listener across ~65 probed ports; configuring another device is out of scope. Network-layer delivery and TCP/UDP non-interception were verified instead.
5. **D-49 low-memory/low-storage constrained emulation:** not run; target was not exhausted and no host emulation fixture was executed for this task.

## 14. Independent audit

**Independent audit: NOT PERFORMED.** No independent reviewer subagent was available in this environment (only a web-research agent is offered; the reviewer agent spawn failed). A main-agent read-only self-check of commit `eddb8bf`, this report and the target evidence found: the D-56 warning text matches the required Russian text exactly; Cancel returns before the single existing Apply call and Confirm uses that same call; `VM_ERR_FORBIDDEN` is handled before the profile/rule validation branches and has regression coverage; Preview redaction/non-mutation paths are unchanged; protected files (`AGENTS.md`, build/install/remove scripts) are untouched; `git diff --check` is clean; no secret values (VPS IPs, UUIDs, subscription URLs, credentials, router address, MACs) were added to the report or ROADMAP (historical ROADMAP lines are pre-existing).

Open material verification gaps (independently identified in this self-check and recorded in §12–§13): (1) D-49 native updater controlled target run/reload/failure/recovery/low-resource/start-stop/missed-schedule evidence is not executable with the fixed compiled `@every 24h` schedule and no supported trigger; (2) LAN-to-LAN application-layer listener delivery was not possible because no other LAN device had an available listener; (3) target real Xray validation rejection and forced start-failure rollback are NOT TESTED; (4) D-54 unknown Flow Offload during an active-policy Apply leaves a sticky `recovery_required`/degraded rollback state until the firewall is restored and the service is restarted plus `vpnmanager.config.recover`. These gaps drive the INCONCLUSIVE conclusion.

## 15. Conclusion

**INCONCLUSIVE.** All implemented Task 268 changes, host checks, ARM64 Test Build/installation, real Chrome verification (except target real Xray rejection), D-54 unknown-state refusal, Scenario 290 lifecycle, router-originated DIRECT probe, LAN-to-LAN network-layer bypass, residual admission-rule cleanup and final state restoration are supported by direct evidence. The required D-49 native updater controlled target run and its dependent reload/failure/recovery/resource/startup evidence could not be executed with the existing supported product mechanisms and authorized operations; target Xray validation rejection and forced start-failure rollback likewise remain NOT TESTED. Phase 6 is NOT ACCEPTED; owner acceptance of Task 268 and Phase 6 is NOT CLAIMED.
