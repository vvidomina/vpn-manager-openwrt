# Task 261 — Chrome HAPP import and real-server routing verification

## 1. Summary and result

Task 261 exercised the installed VPN Manager Test Build through a real Google
Chrome session and Samsung SM-A500F traffic, with the owner's HAPP routing link
and the restored real subscription servers. No production source, API, UI or
routing code was changed. No Test Build install/update/remove, reboot, `fw4
reload`, UCI/DNS/IPv6/Flow Offload change, manual nftables/routing/IP-rule or
conntrack change, manual Xray termination, or non-Samsung test traffic was
performed.

Result: **PARTIAL / NOT READY FOR OWNER ACCEPTANCE.**

- Real Chrome HAPP preview, explicit GeoData-URL confirmation, import, save and
  reopen PASSED with one persisted profile and all 22 ordered rules preserved.
- HAPP preview/import behaviour has concrete defects/limitations: the
  downloaded GeoSite dataset has uppercase categories while HAPP references
  lowercase categories, and the referenced category `root` is absent from the
  downloaded dataset. The imported profile therefore CANNOT be applied; the
  affected real-server test is **BLOCKED**.
- GeoData auto-download absence was confirmed. Explicit Download was performed
  as a separate UI action because the assets were absent and required for the
  Apply test.
- Server selection/apply through Chrome PASSED with a false-negative UI
  notification defect (`validating` reported as "not confirmed" while the
  transaction later committed).
- Real-server routing scenarios 1–6 and 8 PASSED through Samsung SM-A500F;
  scenario 5 and the routing matrix used temporary literal-rule profiles
  because the imported HAPP profile was blocked. Scenario 7 (D-56
  in-flight connection affinity across profile Apply) **FAILED**: the
  in-flight request was terminated in both directions.
- Restoration is clean in policy, devices, profiles, GeoData and service
  state, but **not byte-identical** in settings: `active_profile_id` remains
  `prf_default` because the installed API has no operation to clear an
  explicitly applied active profile. No manual JSON edit was used.

## 2. Baseline, build and environment

- Repository: `/home/user/work/vpn-manager-openwrt`, branch `work`, HEAD
  `ff0f32a9fbc40a40c28d27ac9d09dfef792c5b22`; `main` remained
  `4ce3471c5468049f7b92ef388629e0520783b4af` throughout.
- Installed Test Build: `20270101T122717Z-e999c4f` (`/etc/vpnmanager/manifest.json`
  validated in preflight; not installed, updated or removed by Task 261).
- Router: Xiaomi AX3000T, OpenWrt `25.12.6 r33311-981c978eff`, aarch64.
- Browser: real Google Chrome `159.0.8154.113` headless driven by Puppeteer
  core from a temporary Windows directory.
- Test client: Samsung SM-A500F only (Android 11, armv7l, ADB shell); device
  identifiers and addresses are redacted.
- Test endpoints: `api.ipify.org`, `ifconfig.me`, `ipinfo.io`, `icanhazip.com`,
  `httpbin.org`, `httpbingo.org`, public STUN, and router management endpoints.
- No server addresses, credentials, subscription URLs, HAPP URI/Base64 payload,
  session IDs or device identifiers are recorded in this report. Egress IPs
  are compared only as SHA-256 prefixes:
  - Router WAN / Samsung DIRECT egress: `c5336ae123487c4b`.
  - VPN egress through the restored real server: `1afbcebd79e84ccf`.

## 3. Real Chrome HAPP workflow

### 3.1 Supplied URI handling

The owner's exact `happ://routing/onadd/...` link was supplied. Its Base64
payload contains one space character. The importer rejected the raw supplied
text with:

`VM_ERR_VALIDATION: happ.parse: HAPP routing payload is empty or not a single line`

The same Base64 sequence with that single formatting space removed decoded to
valid documented JSON and was accepted. No Base64 payload content was
reconstructed, regenerated or otherwise modified; only that one whitespace
character was removed. The decoded object has 24 top-level fields.

### 3.2 Preview, confirmation, import, save and reopen

Evidence: real Chrome stage 1 (`stage1.log`, `stage1-results.json`, screenshots
`01-application-open.png` … `06-geodata-sources-url-only.png`). Zero console,
page and failed-request errors were recorded.

- Application and tabs opened: `Профили`, `Конструктор`, `Импорт HAPP`,
  `GeoData`, `Серверы`; no indefinite loading.
- HAPP preview opened and classified every payload field (section 3.3). The
  technical-details block was present but closed.
- Preview itself saved nothing: profile rows remained the two built-ins
  (`Restricted`, `Default`), and cancel/navigation left no persistent change.
- Import was confirmed through the explicit GeoData-URL confirmation control
  and saved exactly one profile `RoscomVPN` (`prf_1a879f79ce731e61`), revision
  `1`, with 22 rules and state `недействителен` while GeoData was missing.
- Profile list reload showed one `RoscomVPN` row, no duplicate.
- Reopening the saved profile preserved all 22 rules, order and actions:
  `block × 3`, `proxy × 5`, `direct × 14`, IDs `happ_1` … `happ_22`;
  `mode = global_proxy`, `default_action = proxy`,
  `domain_strategy = IPIfNonMatch`.
  - 3 BLOCK: `geosite:win-spy`, `geosite:torrent`, `geosite:category-ads`.
  - 5 PROXY: `geosite:google-play`, `geosite:github`, `geosite:twitch-ads`,
    `geosite:youtube`, `geosite:telegram`.
  - 12 DIRECT geosite: `geosite:private`, `geosite:category-ru`,
    `geosite:whitelist`, `geosite:microsoft`, `geosite:apple`,
    `geosite:epicgames`, `geosite:root`, `geosite:escapefromtarkov`,
    `geosite:steam`, `geosite:twitch`, `geosite:pinterest`, `geosite:faceit`.
  - 2 DIRECT geoip: `geoip:private`, `geoip:direct`.
- `RouteOrder` from the link (`block → proxy → direct`) was used without an
  override; `BlockIp` and `ProxyIp` were empty and produced no rules.

### 3.3 Field-by-field classification (all 24 decoded fields)

The preview table is the UI classification; the final column records what was
observed after import/reopen.

| HAPP field | Preview classification | Result / evidence |
| --- | --- | --- |
| `Name` | Imported | Profile named `RoscomVPN`. |
| `GlobalProxy` | Imported | Became `global_proxy` with `default_action=proxy`; 22 rules retained as exceptions. Human summary is not explicit (section 3.4). |
| `RouteOrder` | Imported | Preserved as ordered rule groups. |
| `DomainStrategy` | Imported | Preserved as `IPIfNonMatch`. |
| `DirectSites` | Imported | 12 DIRECT geosite rules. |
| `DirectIp` | Imported | 2 DIRECT geoip rules. |
| `ProxySites` | Imported | 5 PROXY geosite rules. |
| `ProxyIp` | Imported | Empty list; 0 rules. |
| `BlockSites` | Imported | 3 BLOCK geosite rules. |
| `BlockIp` | Imported | Empty list; 0 rules. |
| `Geoipurl` | Service metadata | Registered as GeoIP dataset metadata only after URL confirmation; no automatic download. |
| `Geositeurl` | Service metadata | Registered as GeoSite dataset metadata only after URL confirmation; no automatic download. |
| `LastUpdated` | Service metadata | Kept as reference import data. |
| `DnsHosts` | Deferred | Local DNS names not transferred to the profile (Phase 7). |
| `RemoteDNSType` | Deferred | Recognized; not applied or saved. |
| `RemoteDNSDomain` | Deferred | Recognized; not applied or saved. |
| `RemoteDNSIP` | Deferred | Recognized; not applied or saved. |
| `DomesticDNSType` | Deferred | Recognized; not applied or saved. |
| `DomesticDNSDomain` | Deferred | Recognized; not applied or saved. |
| `DomesticDNSIP` | Deferred | Recognized; not applied or saved. |
| `FakeDNS` | Deferred | Recognized; rules run without FakeDNS. |
| `DomesticDns` | Unsupported | Reported as unknown HAPP field; not saved. |
| `RemoteDns` | Unsupported | Reported as unknown HAPP field; not saved. |
| `UseChunkFiles` | Unsupported | Unsupported in Phase 6; not saved. |

### 3.4 Preview/import/UI discrepancies

1. **`GlobalProxy` clarity:** the human-visible preview says only "Поле
   «GlobalProxy» — Будет перенесено в профиль." and does not explicitly state
   the resulting PROXY default action. The profile did become `global_proxy`
   with `default_action=proxy`, and the 22 rules were retained as exceptions,
   while the importer warning notes that HAPP may ignore rules when
   `GlobalProxy` is true. The UI announced 3 profile differences and 2
   additional remarks, but the collapsed technical details were not expanded
   in the captured evidence.
2. **Mode help versus compiler:** the UI help text for `global_proxy` says rules
   are unused, while the imported profile compiles and applies the 22 rules as
   exceptions. The preview correctly warns about the semantic difference; the
   help text is misleading.
3. **Duplicate lists:** deferred and unsupported sections render each entry
   twice: a localized human label plus a raw field/description duplicate
   (including `RemoteDns: Unknown HAPP field; not imported` and
   `UseChunkFiles: UseChunkFiles is unsupported in Phase 6...`).
4. **DNS classification split:** `DnsHosts`, `FakeDNS` and the six granular DNS
   fields are deferred, while the extra decoded `RemoteDns`/`DomesticDns`
   objects are unsupported "unknown HAPP field"; no DNS field is imported.
5. **No auto-download:** preview and import state explicitly that GeoData URLs
   are metadata only and require a separate Download action.

### 3.5 GeoData behaviour and imported-profile Apply blocker

Evidence: stage 2 (`stage2.log`, `stage2-results.json`, screenshots
`07-overview-enabled-default.png` … `12-overview-active-state.png`), GeoData
API responses, and router files.

- Preview/import/save did not download anything. Both HAPP GeoData URLs were
  registered as metadata-only datasets (`happ_geoip_2d35e1a2bc0d`,
  `happ_geosite_134a7189ff6f`) and the profile stayed `недействителен`.
- Apply before download was deliberately attempted after enabling intent and
  failed without auto-download:
  `VM_ERR_VALIDATION: vpnmanager.profiles.apply: rule happ_1 geosite:
   VM_ERR_VALIDATION: geodata.reference: dataset is not available locally`.
  No files were created.
- Because the assets were absent and required for the Apply test, explicit
  Download was clicked in the real Chrome UI for both datasets, separately
  from preview/import/save. Both downloads completed:
  - GeoIP file 291,936 bytes; categories `DIRECT`, `PRIVATE`, `WHITELIST`
    (3, uppercase).
  - GeoSite file 68,403 bytes; 24 categories, all uppercase: `APPLE`,
    `CATEGORY-ADS`, `CATEGORY-GEOBLOCK-RU`, `CATEGORY-RU`, `EPICGAMES`,
    `ESCAPEFROMTARKOV`, `FACEIT`, `GITHUB`, `GOOGLE-DEEPMIND`,
    `GOOGLE-PLAY`, `MICROSOFT`, `ORIGIN`, `PINTEREST`, `PRIVATE`, `PUSH`,
    `RIOT`, `STEAM`, `TELEGRAM`, `TORRENT`, `TWITCH`, `TWITCH-ADS`,
    `WHITELIST`, `WIN-SPY`, `YOUTUBE`.
  - Both rows became `доступен`; no foreign `geoip.dat`/`geosite.dat` existed.
- Apply of the imported profile after download **FAILED**:
  `VM_ERR_VALIDATION: vpnmanager.profiles.apply: rule happ_1 geosite:
   VM_ERR_VALIDATION: geodata.reference: category "win-spy" is not in dataset
   happ_geosite_134a7189ff6f`.
  Validation compares category names case-sensitively: HAPP supplies lowercase
  categories and the downloaded dataset exposes uppercase names. In addition,
  `geosite:root` (rule `happ_15`) has no `ROOT` category in the downloaded
  24-category GeoSite dataset even if case were normalized; the lowercase
  GeoIP references `private`/`direct` likewise do not match the uppercase
  `PRIVATE`/`DIRECT` categories. The profile stayed `недействителен` and was
  never applied. This is a product/data compatibility defect, not fixed here.

## 4. Server readiness and server selection/apply

- Subscription state was `ok`, with 3 enabled non-restricted servers and all
  credentials present: VLESS Reality TCP, VLESS XHTTP, and Hysteria2.
- Server selection UI was exercised in real Chrome (screenshots
  `11-server-selection-ui.png`, `13-server-selection-before.png` …
  `17-server-auto-applied.png`; results `server-selection-results.json`,
  `server-apply-manual.json`, `server-apply-auto.json`); no console/page/request
  errors were recorded.
- Clicking **Сохранить выбор** for one enabled server changed only the
  candidate: notifications said the candidate differed and saved settings were
  not active; running Xray remained on the previous automatic configuration.
- Clicking **Применить конфигурацию** (confirm dialog accepted) started the
  D-06 transaction. The UI immediately showed a false-negative notification
  `Применение не подтверждено: транзакция завершилась в состоянии validating.`
  while the transaction was still running. After reload the page showed the
  configuration applied, selection manual, revision `221688982`; API status
  showed `mode=manual`, `override_server_id` and `applied.manual_server_id`
  for the selected server, `strategy=random`, `application_state=applied`,
  policy generation `2` synchronized/listener ready; Observatory marked only
  the selected server `selected=true/alive=true`. Samsung follow egress was
  VPN hash `1afbcebd79e84ccf`, confirming traffic through the selected-server
  configuration (server-specific egress identity was not separately asserted
  here).
- Restoring **Автоматически (по стратегии)** through the UI produced the same
  transient false-negative `validating` notification, then applied
  automatically: API status `mode=auto`, no override, `applied.selection_mode=auto`,
  revision `307779967`, policy generation `3` synchronized; Samsung egress
  remained VPN hash `1afbcebd79e84ccf`.
- Observation: saving selection alone does not apply it, and the Apply
  confirmation notification races the transaction and can wrongly report
  failure. The final state was correct in both cases.

## 5. Real-server routing scenarios (Samsung SM-A500F only)

Before every traffic scenario the 15 Device Manager records were enumerated
and all 14 non-Samsung records were set and read back as `always_direct`; the
Samsung record was set and read back to the required mode (`follow` or
`always_direct`). No unknown device or non-Samsung traffic was used. The
imported HAPP profile could not be applied (section 3.5), so scenarios that
need a working profile used temporary profiles created through supported APIs,
with literal domains/ports and no GeoData; those profiles were removed during
restoration.

| Scenario | Result | Evidence |
| --- | --- | --- |
| 1 — DIRECT baseline / Always DIRECT / UDP override | **PASS** | Before enabling, Samsung follow reached four IP endpoints with HTTP 200 and WAN hash `c533…`; router WAN and STUN matched. With Xray on Default global proxy, Samsung follow returned VPN hash `1afb…`; Samsung `always_direct` returned WAN hash `c533…`. UDP allowlist override was verified in scenario 6: allowlist `3478` + Samsung `always_direct` returned WAN hash `c533…`. |
| 2 — Global Direct | **PASS** | Temporary `global_direct`/default-DIRECT profile applied committed; policy synchronized; Samsung follow returned HTTP 200 WAN hash `c533…` on `api.ipify.org` and `ifconfig.me`, distinct from VPN hash `1afb…`. |
| 3 — Global Proxy with restored real server | **PASS** | Built-in `Default` (`global_proxy`) applied committed (`op-3`); Xray process running, policy `capture` synchronized, generation 5, listener ready, Observatory 3/3 alive (~383–427 ms). Samsung follow returned HTTP 200 VPN hash `1afb…` on both `api.ipify.org` and `ifconfig.me`, distinct from WAN hash `c533…`. Caveat: overview/API daemon state still displayed `STARTING` with reason `not_implemented` despite running process and verified egress. |
| 4 — Selective PROXY/DIRECT/BLOCK | **PASS** | Temporary selective profile: exact `api.ipify.org` PROXY → VPN hash `1afb…`; exact `ifconfig.me` DIRECT → WAN hash `c533…`; exact `icanhazip.com` BLOCK → curl rc 35 (TLS disconnect), while the same endpoint under control Global Direct returned HTTP 200 WAN hash `c533…`. |
| 5 — Condition semantics and rule order | **PASS** | Temporary profiles: domain+port AND matched port 80 BLOCK (`http://api.ipify.org` rc 52); port 443 mismatch fell through to next PROXY rule → VPN hash `1afb…`; OR within one domain list (`ipinfo.io`, `icanhazip.com`) both PROXY → VPN hash, unmatched `ifconfig.me` DIRECT → WAN hash; default DIRECT and default PROXY catch-all both verified; first-match order reversal changed `api.ipify.org` from BLOCK (block-first, rc 35) to DIRECT (direct-first, HTTP 200 WAN hash `c533…`). **Imported HAPP rules/order could not be tested because Apply is blocked.** |
| 6 — UDP allowlist and Always DIRECT override | **PASS** | With Default global proxy and empty allowlist, Samsung follow STUN mapped WAN hash `c533…` (DIRECT, not firewall-blocked). With allowlist `[3478]`, Samsung follow STUN mapped VPN IP hash `1afb…`, matching TCP VPN egress (tunneled; no silent fallback). With allowlist `[3478]` and Samsung `always_direct`, STUN mapped WAN hash `c533…` (override works, not blocked). After restoring allowlist `[]` and Samsung follow, STUN mapped WAN hash `c533…` again. |
| 7 — D-56 long-lived TCP across profile Apply | **FAIL** | `https://httpbin.org/delay/15` is rejected by the endpoint with HTTP 400 `invalid duration: duration 15s longer than 10s` (also `httpbingo.org/delay/15`); the maximum accepted `delay/10` was used. Control with no policy change completed in 10.8 s, HTTP 200, origin WAN hash `c533…`. **Forward:** established DIRECT request, Global Proxy applied at ~2.5 s → request failed at 6.1 s with curl rc 56 `BoringSSL SSL_read: Success`; Xray PID changed `19035→19164`; new connections returned VPN hash `1afb…`. **Reverse:** established PROXY request, Global Direct applied at ~2.5 s → request failed at 6.7 s with curl rc 56; Xray PID changed `19164→19220`; new connections returned WAN hash `c533…`. The in-flight connection did not survive profile Apply, contrary to the D-56 connection-affinity promise. No manual conntrack flush was executed; conntrack counts did not show a global flush, so the observed termination correlates with the profile Apply/Xray restart path. |
| 8 — Management plane while interception active | **PASS** | With policy active/synchronized (generation 22): SSH to router and `ubus call system board` rc 0; authenticated LuCI page 200 (4,106 bytes), unauthenticated 403; LuCI static profile JS 200 and 83,410 bytes via router localhost and via Samsung LAN; authenticated LuCI via Samsung 200; authenticated ubus `vpnmanager.status` result code 0, ready true, policy synchronized/present; unauthenticated ubus denied with `Access denied` (-32002). |

Additional observations from active-policy runs:

- Overview reported `Состояние демона: STARTING` and reason
  `признаки S2–S6 в этапе 1 не наблюдаются (not_implemented)` while Xray,
  listener and synchronized policy were active and real egress worked. This
  status/label inconsistency was present in stage 2 and scenarios 3–8 and is
  reported separately from the verified traffic results.
- No page/console/request errors were recorded by Chrome in stage 1, stage 2,
  or the server-selection/apply runs; user-visible notifications still showed
  the failures and false-negative noted above.

## 6. Restoration and final state

Restoration used supported APIs only; no JSON file was manually edited.

- Enabled state was returned to implicit Default (`prf_default`) before
  disabling intent, because `profiles.remove` refuses the active profile.
- Intent was disabled through `vpnmanager.disable`; Xray stopped; state became
  `DISABLED_BY_USER`, reason `intent=disabled`.
- All six task-created temporary profiles and the imported `RoscomVPN` profile
  were removed (`profiles.remove`, confirm true); only built-ins `Restricted`
  and `Default` remain; assignments are empty and no assignments file exists.
- Both HAPP GeoData datasets were deleted (`geodata_delete`, confirm true);
  `/usr/share/xray/*.dat` is absent; registry is back to empty datasets.
- All 15 device records were restored to `follow` and read back.
- After `disable`, the product intentionally kept a D-22 DIRECT-fallback policy
  table/rule/route (`MANUAL_STOP_DIRECT_FALLBACK`). Because baseline has no
  `inet vpnmanager` table/IP rule/table 1000, the service was restarted through
  `/etc/init.d/vpnmanager restart` (no reboot, no reinstall, no `fw4 reload`,
  no manual nft/ip/conntrack change). Final `vpnmand` PID `20826` is running,
  Xray is not running, and there is no project table, owned IP rule or route
  table 1000.
- Temporary rpcd session was destroyed; Samsung `/data/local/tmp/t261_*`
  helper/files, router `/tmp/t261*`, and Windows browser temp directory were
  removed.

Final checks:

| Item | Baseline | Final | Result |
| --- | --- | --- | --- |
| `settings.json` | `a10ca2f9…b86f` (packaged default; no `active_profile_id`) | `262123e1…c6a0` | **DIFF** — only added line is `"active_profile_id": "prf_default"`; intent disabled, strategy random, selection auto, allowlist empty, direct_on_failure true, all other fields unchanged. |
| `settings.candidate.json` | `949d45dd…af56` | `6ca34b5d…0379` | **DIFF** — same `active_profile_id` difference; revision `307779967` vs baseline `455562921`. |
| `profiles.json` | `e8437911…2a04d9` | same | PASS |
| `devices.json` | `9e9b6e49…b7b9b6` (15-record all-`follow` baseline used after initial enumeration) | same | PASS. Note: the earlier preflight raw file hash `d6cff9d9…` predated the 15th device record; final is the 15-record all-follow state. |
| `geodata.json` | `bf01dc01…e9f265` | same | PASS |
| `servers.json` | `c04903e3…baf47e` | same | PASS |
| `subscriptions.json` | `a1db7b04…fb1bb4` | same | PASS |
| Admission `.nft` | `93067419…cc9be` | same | PASS; `fw4 check` rc 0; admission count 1 |
| API state | disabled, no Xray, no policy | `DISABLED_BY_USER`; process running false; policy present false, generation 0, inactive | PASS |
| Flow Offload | disabled / disabled | disabled / disabled, warning false | PASS |
| Service / autostart | running, no `/etc/rc.d` links | running (`vpnmand` PID 20826), no `/etc/rc.d` links | PASS (PID changed by controlled daemon restart) |

Residual restoration limitation: once a profile is explicitly applied, the
installed public API has no operation to clear `active_profile_id`
(`config.set` rejects that field; `profiles.remove` refuses the active profile;
`profiles.apply` always sets a non-empty ID). This leaves a semantic Default
selection and a single-field settings/candidate byte difference and a new
revision. Product-owned audit/transaction/last-good files were also updated by
the authorized operations. Byte-for-byte restoration of `settings.json` was
therefore not achieved; this needs a product capability and/or owner decision,
not a manual edit.

## 7. Defects, limitations and risks

1. **BLOCKER — imported HAPP profile cannot be applied with its own GeoData:**
   case-sensitive lowercase HAPP category names versus uppercase dataset
   categories (`win-spy` error), plus missing `ROOT` category in the downloaded
   provider GeoSite dataset and case mismatch for GeoIP `private`/`direct`.
2. **FAIL — D-56 in-flight connection affinity on profile Apply:** both
   direct-established and proxy-established `/delay/10` requests failed with
   curl rc 56 during profile Apply, while new connections used the new profile.
3. **UI false-negative Apply result:** "Применить конфигурацию" reports
   `Применение не подтверждено: транзакция завершилась в состоянии validating.`
   while the transaction subsequently commits; reload shows applied.
4. **Status inconsistency:** overview/API reports `STARTING` with
   `not_implemented` while Xray listener, synchronized policy and real egress
   are active.
5. **Preview/UI discrepancies:** vague `GlobalProxy` human summary; duplicate
   deferred/unsupported entries; `global_proxy` help says rules unused while
   imported rules are applied as exceptions; collapsed technical details hide
   the three profile deviations/two remarks.
6. **Restoration residual:** no API to clear an explicit active profile ID;
   settings/candidate hashes and revision differ from baseline as above.

## 8. Statuses

Statuses are separate and none implies another.

- **Implemented:** NOT APPLICABLE — no production code change in Task 261;
  report and minimal roadmap update only.
- **Host-tested:** NOT PERFORMED for new source; no source changed. Prior host
  evidence for the installed build is unchanged.
- **Built:** NOT PERFORMED — installed Test Build `20270101T122717Z-e999c4f`
  was used as found and not rebuilt or modified.
- **Installed:** PRESENT AND VALIDATED AT PREFLIGHT — not installed, updated,
  removed or reinstalled in Task 261.
- **Router-tested:** PARTIAL / FAIL — scenarios 1–6 and 8, server
  selection/apply, GeoData behaviour and cleanup checks passed on AX3000T;
  imported-profile Apply BLOCKED by GeoSite/validation mismatch; scenario 7
  D-56 FAIL; settings/candidate restoration not byte-identical due
  `active_profile_id`.
- **Browser-tested:** PASS for real Chrome `159.0.8154.113` HAPP
  preview/import/save/reopen/GeoData UI/server selection UI with zero
  console/page/request errors; imported-profile Apply failed as recorded;
  UI false-negative and status-label discrepancies recorded.
- **Hardware-tested:** PARTIAL — Samsung SM-A500F only; scenarios 1–6 and 8
  PASS, scenario 7 FAIL, imported HAPP profile routing BLOCKED; no non-Samsung
  traffic.
- **Independently audited:** NO.
- **Owner-accepted:** NO.
- **Phase 6:** NOT ACCEPTED.

## 9. Evidence

Task evidence is outside the repository in `/home/user/work/task261-work/`:
`preflight-raw.log`, stage 1/2 browser logs and JSON, HAPP preview report text,
stage 1 screenshots `01`–`06`, stage 2 screenshots `07`–`12`, server selection
and apply screenshots `13`–`17`, `server-selection-results.json`,
`server-apply-manual.json`, `server-apply-auto.json`, `geodata-after-download.json`,
`scenario2.log` … `scenario8.log`, isolation logs, STUN/UDP observations,
conntrack count observations, restoration/final verification logs and state
JSON, and `final-verify.log`. Raw screenshots, HAPP URI and temporary session
secret are not committed; temporary session, Samsung helper and Windows temp
files were removed.
