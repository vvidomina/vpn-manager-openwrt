# Task 258 — Phase 6 iterative Profiles/GeoData router and real-Chrome verification report

## 1. Result

Task 258 completed the correction and repeat cycle for the Task 257 Profiles/GeoData browser blocker and ran the authorized GeoData and Routing Profile Builder checks in real Chrome `159.0.8154.113` on the Xiaomi AX3000T.

Two real Profiles view defects were fixed and verified:

1. The Task 257 render crash (`Cannot set properties of undefined (setting 'input')`) caused by assigning handlers through non-existent `.attrs` objects on LuCI `E()` elements. Handlers now use DOM event listeners; the shared host DOM stub no longer exposes `.attrs`, and checks reject the old pattern.
2. A new Browser-only defect found during this task: reopening a profile showed multi-value exact-domain, domain-suffix and IP fields concatenated without a separator, because newline-joined values were put into `<input type="text">` and the browser strips newlines. Values now use comma-space separators, which `splitValues` already accepts.

Real-Chrome verification passed **35/35 GeoData checks** and **47/47 Routing Profile Builder checks**, with zero console errors, page errors or failed requests. The router was returned to the preserved-data, no-activation state with the latest Test Build installed.

**Remaining blocker requiring owner input:** the required generated-Xray-configuration preview check cannot be performed in the existing implementation. The Profiles UI has no generated-config Preview control and the `vpnmanager.profiles` API has no preview method; only the HAPP/provider JSON import preview (`Предпросмотр импорта`) exists, and that was verified as non-activating. No representative generated Xray configuration can therefore be obtained from an actual Builder Preview, and pinned Xray `v26.11.9` structural validation of such Builder output was not performed. This is a requirement/implementation mismatch, not a passing check. No unapproved production feature, activation path or fabricated output was introduced. Owner decision is required: add a non-activating Builder configuration-preview feature or amend this verification requirement.

## 2. Scope and workspace

- WSL2 repository: `/home/user/work/vpn-manager-openwrt`, branch `work`.
- Baseline before Task 258 fixes: `3eba89b822ad310208a5881fa66473906c58b356`.
- `main` and `origin/main` remained unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Commits on `work` for this task:
  - `87aa8e59137452f6c62a11625f08f1bf46c2c93e` — `fix: bind Profiles view handlers with DOM events`
  - `4116dbb38ea7c8fa29dfcd7fde06da1b37e68439` — `fix: keep multi-value profile inputs readable`
- No changes to `AGENTS.md` or `tools/build-test.sh`; no reset, rebase, amend or force-push.

## 3. Changes

### 3.1 Handler binding fix (Task 257 blocker)

- `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`: replaced all `.attrs.input` / `.attrs.change` handler assignments with `addEventListener`.
- `tools/luci/rpc-sandbox.js`: replaced the synthetic `.attrs` element with a DOM-like stub using attributes, listeners, `click()`, `dispatchEvent()`, events passed through `E()` attributes, and null/undefined attribute skipping.
- `tools/luci/check-*.js`: adapted checks to DOM methods/getAttribute/click/dispatchEvent; added regression assertions in `check-routing-editor.js` that rendered elements have no `.attrs` property, that old `.attrs.input = ...` throws `TypeError`, and that input/change listeners still update JSON.

### 3.2 Multi-value separator fix (new real-Chrome defect)

- `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`: `joinValues()` now joins with `', '` instead of `'\n'`.
- `tools/luci/check-routing-editor.js`: added multi-entry exact-domain, domain-suffix and IP fixtures and asserted their rendered input values remain comma-space separated on profile reopen.

## 4. Host verification

Focused host check on the final tree:

- `node tools/luci/check-routing-editor.js` — PASS (`PASS LuCI routing editor (visual/JSON sync, GeoData, HAPP, transactional apply)`).
- Earlier in this task iteration, the other focused LuCI checks also passed on the fixed tree: `check-config-candidate`, `check-datetime`, `check-devices`, `check-logs`, `check-profile-state`, `check-profiles-assign`, `check-routing-editor`, `check-rpc-contract`, `check-rpc-errors`, `check-ui-hygiene`. After the separator-only change, `check-routing-editor.js` was rerun and passed; the other checks were not rerun because their code paths were unchanged.
- `check-artifacts.js` / `test-artifacts.js` were not rerun in the complete repository layout; the build and install were verified directly on the resulting artifact and router.

## 5. Build verification

ARM64 Test Build built with unchanged `tools/build-test.sh` and wrapper environment (`GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `VERSION=0.2.0-lifecycle`, pinned Xray binary):

- Build ID: `20270101T040007Z-4116dbb`
- Version: `0.2.0-lifecycle`
- Source commit: `4116dbb38ea7c8fa29dfcd7fde06da1b37e68439`
- Payload: 17 files
- `BUILD` SHA-256: `ebf1e07c03007d19c7d64baf53db09e5f6044c4f0b7259f1f53a4d07ddcf783c`
- `install-manifest.txt` SHA-256: `3563fab62dd03039321b316135894ec1df22c97e691813a4f52cea91ef29dae6`
- `profiles.js` SHA-256: `d51978a66a9cdcb023947a26ec437de86c7b69d7ef783296df96afa96a8f5535`
- `vpnmand` SHA-256: `fa5efd6fa108c9fc4559cfcec60849f46df35255ef1518438f2a7a0429b73f23`
- `xray` SHA-256: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`
- `vpmtestctl` SHA-256: `29262abbc4aaa864b857bf9cbf180643b6311f6f770e4cb78e4ed2048b0162fd`

## 6. Router install verification

Authorized operations on Xiaomi AX3000T, OpenWrt 25.12.6 r33311-981c978eff (aarch64):

- Stopped the previous UI-only `vpnmand` before removal; service inactive, no `vpnmand`/`xray` processes.
- Ordinary removal via `tools/test-remove.sh` (no `--all`, no `--confirm-delete-data`):
  - dry-run exit 0; real run exit 0.
  - Removed 17 payload files; `/etc/vpnmanager` data hashes preserved; `/usr/share/xray` empty.
- Install via `tools/test-install.sh` with the new Test Build:
  - dry-run exit 0; real run exit 0.
  - Installed manifest `/etc/vpnmanager-test/manifest.json` SHA-256: `15924753092c07d4b2298bb16d9ea5a7fe3180cb356c6e52e400cf99a232e732`, status `installed`.
  - `vpmtestctl validate-manifest /etc/vpnmanager-test/manifest.json` exit 0.
  - All 17 installed file SHA-256 values match the manifest; modes are correct; owner/group are `root:root` (uid/gid 0).
  - No `/etc/rc.d` links; `enabled` exit 1; service inactive before explicit start.
  - No VPN Manager/Xray process, no interception; nftables tables only `inet fw4`; IP rules default; flow-offload UCI keys unset.
- Started `vpnmand` only for UI verification: start exit 0, 13 `vpnmanager` ubus objects, `intent=disabled`; no Xray process, no `/etc/vpnmanager/xray`, no interception.
- After verification, stopped `vpnmand` and verified final read-only state (section 9).

## 7. Real-Chrome verification

Browser: real Chrome `159.0.8154.113` headless on Windows with a fresh temporary profile. Authentication used a temporary rpcd session with the three installed VPN Manager access groups, per-method ubus grants for the installed VPN Manager ACL methods, and the base read-only `uci`/`file` grants needed by the LuCI shell. Session ID, token and router address are not recorded. Each view was loaded over the temporary session; no screenshots contain credentials or router address.

### 7.1 GeoData and initial render — 35/35 checks passed

Verified in Chrome:

- `/cgi-bin/luci/admin/services/vpnmanager/profiles` returns HTTP 200 and renders the full Profiles page: no `Loading view…`, no session error, expected headings and controls, zero console/page/request errors.
- Initial saved profiles: built-ins `Restricted` and `Default`, revision 1.
- Initial GeoData: two system datasets (`system_geoip`, `system_geosite`), both `недоступен (только URL зарегистрирован)`, no categories and no local files; `/usr/share/xray` empty and no registry entries initially. No seed fabrication and no automatic download.
- URL registration through the UI (`vpm258_url`, test-only metadata URL `https://example.invalid/vpm258.dat.gz`):
  - metadata row appears as unavailable URL-only dataset;
  - registry metadata updated; `/usr/share/xray` stays empty; explicit Download button is shown but was **not** clicked;
  - foreign `geoip.dat`/`geosite.dat` are not created or touched.
- Invalid local `.dat` upload through the UI is rejected before publication:
  - UI showed `VM_ERR_VALIDATION: geodata.upload: malformed geoip geodata: unsupported protobuf wire type`;
  - no dataset row, no asset file, no temp file, no registry entry.
- Valid local uploads through the UI using minimal task-only synthetic protobuf fixtures (created for this test, not production seed, removed afterwards):
  - GeoIP `.dat` uploaded as `VPM258 GeoIP` / `vpm258_geoip` → only owned `/usr/share/xray/ovpnmngr_geoip_vpm258_geoip.dat`; SHA-256 matches fixture; categories `vpm258_block`, `vpm258_private`; registry entry recorded.
  - GeoSite `.dat.gz` uploaded as `VPM258 GeoSite` / `vpm258_geosite` → stored decompressed as owned `/usr/share/xray/ovpnmngr_geosite_vpm258_geosite.dat`; SHA-256 matches decompressed fixture; categories `vpm258_sites`, `vpm258_sites2`; registry entry recorded.
  - `/usr/share/xray` contained exactly the two owned files; foreign `geoip.dat`/`geosite.dat` remained absent/untouched.
  - Categories display correctly; URL-only dataset remained unavailable after local imports.
- No automatic Download occurred; `geodata_download` was never called. Only the explicit Download button was observed and left unclicked.

### 7.2 Routing Profile Builder — 47/47 checks passed

Verified in Chrome:

- Created a Selective profile with `default_action=direct`, `domain_strategy=IPOnDemand`, and 3 ordered rules through the visual editor:
  - Rule 1 (`block`): exact domain, domain suffix, two IPs/CIDRs, ports `443, 8443-8444`, GeoIP dataset/category and GeoSite dataset/category;
  - Rule 2 (`proxy`): exact domain and port `80`;
  - Rule 3 (`direct`): domain suffix.
- JSON view preserved rule order, arrays, OR values within a type, conditions across types, actions, GeoData references and `domain_strategy` exactly.
- Validation errors:
  - Client port syntax error (`bad`) showed inline error and preserved the previous valid ports.
  - Server rejected numeric out-of-range port `70000` on Save with `invalid port range`; no profile was created.
  - Server rejected a JSON-added rule referencing a missing category in an available dataset (`category "missing_category" is not in dataset vpm258_geosite`); no profile was created.
  - After restoring valid JSON, save succeeded.
- Saved profile revision 1; GeoData table showed profile/rule references for both custom datasets.
- Reopened profile preserved all fields, order, JSON model and GeoData references; multi-value inputs reopened with comma-space separators (`198.51.100.0/24, 203.0.113.0/24`, etc.), confirming the separator fix.
- Reordered Rule 3 above Rule 2 in the visual editor → order `rule_1`, `rule_3`, `rule_2` in both visual and JSON editors.
- Edited name and `domain_strategy` to `AsIs` through the JSON editor; header controls updated, order stayed intact; Save produced revision 2.
- Second reopen preserved revision 2, order, strategy and GeoData references; GeoData usage followed the renamed profile.
- HAPP/provider JSON Preview (`Предпросмотр импорта`) showed diagnostics and the URL-confirmation warning; it did not mutate profiles, GeoData registry/datasets, or start/activate Xray.
- Missing GeoData readiness: a saved profile referencing the URL-only unavailable dataset in the Builder was saved at revision 1 and presented as `недействителен` (invalid) with the unavailable dataset and profile reference visible in the GeoData library; no activation occurred.
- UI deletion with confirmation removed both task-created profiles and all three task-created GeoData datasets; system datasets remained protected URL-only; GeoData references were released; `/usr/share/xray` and registry became clean.
- After full Builder flow:
  - `settings.json`, `settings.candidate.json`, `devices.json` hashes unchanged;
  - `profiles.json` hash restored to original `e84379118c7884c7423e5499c2ccbf59f6186dec44322666f34ec3f2092a04d9`;
  - no Xray process or `/etc/vpnmanager/xray`; no active profile/activation.
- Overview page loaded HTTP 200 with no session or console/page errors; reported `intent=disabled` and Xray stopped.
- Across the Builder flow: zero console errors, zero page errors, zero failed requests.
- Screenshots saved under `/home/user/work/task258-work/screens/`:
  `01-profiles-initial.png`, `02-geodata-url-registered.png`, `03-geodata-assets-uploaded.png`, `04-builder-saved.png`, `05-builder-edited-reopened.png`, `06-happ-preview.png`, `07-missing-geodata-saved.png`, `08-profiles-clean.png`, `09-overview-clean.png`.

### 7.3 Generated Xray config preview — BLOCKED / NOT PERFORMED

The following required Task 257/258 verification could not be executed:

- Browser check for a generated-Xray-configuration preview control.
- Obtaining a representative generated configuration from the actual Builder Preview.
- Structural validation of that Builder output with pinned Xray `v26.11.9`.

Evidence of the requirement/implementation mismatch:

- Real Chrome Profiles page has no generated-config preview control. The only preview control is `Предпросмотр импорта` for HAPP/provider JSON import, which was tested and does not show an Xray configuration.
- The installed `vpnmanager.profiles` ubus methods are `list`, `get`, `save`, `remove`, `assign`, `apply`, `happ_preview`, `happ_import`, and `geodata_*`; there is no configuration preview method.
- `vpnmanager.config.get` exposes settings/candidate only and `vpnmanager.config.validate` validates settings only. The internal compile + `xray run -test` path belongs to the transaction/activation pipeline (`engine.PrepareCandidate` / `config.apply`), which is not a preview and is not authorized for this task.
- Therefore no source inspection, mock, internal call or fabricated config was substituted. `Preview/Save must not activate` was verified only for the available HAPP Preview and Builder Save paths (no mutation/activation, no Xray process/config).

Owner decision required: either add/authorize an explicit non-activating Builder configuration-preview feature (with its UI/API and tests), or amend the Task 257/258 verification requirement. Until then this required scenario is NOT PASSED.

**Task 266 status update (2027-01-02).** The implementation gap described above is closed by Task 266: `vpnmanager.profiles.preview` and the Builder **Preview Xray configuration** action now exist, with compiler-path equivalence, redaction, pinned Xray v26.11.9 validation and non-mutation host evidence (see `analysis/266-routing-profile-builder-xray-preview-report.md`; verification criterion tracked in `analysis/23-test-plan.md`). The historical evidence and status above are preserved unchanged. Real Chrome verification against a newly installed Test Build was NOT PERFORMED: router replacement was aborted at preflight because the owned `vpnmanager:tproxy-input` firewall4 admission rule is loaded and `tools/test-remove.sh --dry-run` refuses ordinary removal without an authorized firewall reload or reboot, which Task 266 does not authorize. The Task 258 §7.3 browser criterion is therefore still open on target.

**Task 266 follow-up (2027-01-02, owner-authorized firewall reload).** After the owner authorized the firewall reload needed for Task 266, the owned admission rule was unloaded with controlled `fw4 check`/`fw4 reload` (owned static include temporarily moved aside and restored unchanged before removal), old Test Build `20270102T012323Z-f334fce` was removed with ordinary `tools/test-remove.sh` preserving data, new ARM64 Test Build `20270102T093631Z-1b4e1e8` was installed with `tools/test-install.sh`, and VPN Manager was started only for UI verification. Real Google Chrome `159.0.8154.113` verified the complete Preview workflow: unsaved Builder contents in the request, redacted generated Xray configuration, actual pinned Xray v26.11.9 validation success, invalid-rule error preserving edits, restored success, no Save/Apply RPC and unchanged saved profiles/revisions, intent/disabled state, Xray process, interception, Policy state and data hashes, with no console/page errors. VPN Manager was stopped afterwards, the temporary rpcd session destroyed and router temp staging removed. Canonical RoscomVPN DEFAULT.JSON Chrome Preview was not run because GeoData is unavailable and downloads are not authorized; the successful scenario used a valid unsaved edit of built-in Default. The Task 258 §7.3 browser criterion is closed on target by this evidence; historical sections above are preserved unchanged. Phase 6 remains NOT ACCEPTED and owner acceptance is NOT CLAIMED. Report: `analysis/266-routing-profile-builder-xray-preview-report.md`.

## 8. Cleanup and final router state

- `vpnmand`: stopped; `/etc/init.d/vpnmanager status` returns `inactive` (rc 3); `enabled` rc 1; no `/etc/rc.d` links.
- No `vpnmand` or `xray` process; no VPN Manager ubus objects; no VPN nftables table/rules; nftables tables only `inet fw4`; default IP rules; flow-offload UCI keys unset.
- No `/etc/vpnmanager/xray`; `/usr/share/xray` empty.
- `/etc/vpnmanager/geodata.json` remains as an empty owned registry (`{"schema_version":1,"datasets":[]}`) left by the UI deletion lifecycle; no task datasets or assets remain. System datasets remain URL-only metadata with no generated seed files. Foreign `/usr/share/xray/geoip.dat`/`geosite.dat` were never created or touched.
- Data hashes after all tests:
  - `settings.json`: `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f`
  - `profiles.json`: `e84379118c7884c7423e5499c2ccbf59f6186dec44322666f34ec3f2092a04d9` (original restored)
  - `devices.json`: `d6cff9d986db621f6b6ad4787b80d08ff628b35c8d25418a15d6fffd221437f9`
  - `settings.candidate.json`: `949d45dd6333c049e2e0532e21093b68733a7186807e80461c119cc3f7a1af56`
- `/etc/crontabs/root` contains only the owned logrotate line (other entries preserved).
- Latest Test Build `20270101T040007Z-4116dbb` remains installed; `/etc/vpnmanager-test/manifest.json` validates (rc 0), installed `profiles.js` hash matches built artifact.
- Temporary rpcd session destroyed; temporary router `/tmp/vpm258-src` and task temporary files removed; temporary session/secret files removed; Windows browser/host temp directories and workspace edit scripts/directories removed after report preparation.
- No VPN activation, Xray start, interception, firewall/routing/DNS/conntrack/flow-offload change, traffic test, package-manager operation, reboot or full removal was performed. No independent audit or owner acceptance was performed.

## 9. Statuses

- **Implemented:** PASS — Profiles handler binding and multi-value input separator fixes; host DOM stub and regression checks updated.
- **Host-tested:** PASS for focused LuCI checks (`check-routing-editor.js` on the final tree; other focused LuCI checks passed on the tree before the separator-only change). Complete `check-artifacts`/`test-artifacts` not rerun in full repository layout; build/install verified directly.
- **Built:** PASS — Test Build `20270101T040007Z-4116dbb`, 17 files, hashes recorded in section 5.
- **Installed:** PASS — ordinary remove and install exit 0; manifest validates; 17 files match hashes, modes and `root:root`; autostart disabled.
- **Router-tested:** PARTIAL — authorized remove/install, inactive daemon/UI, GeoData and Builder browser operations verified on AX3000T; generated-config preview validation NOT PERFORMED; VPN/traffic test NOT AUTHORIZED / NOT PERFORMED.
- **Browser-tested:** PARTIAL — real Chrome Profiles/GeoData render, GeoData 35/35 and Builder 47/47 checks PASS with no console/page errors; generated-Xray-configuration preview check BLOCKED because no preview feature exists.
- **Hardware-tested:** PARTIAL — install/inactive-state/UI GeoData/Builder flows passed on AX3000T; generated-config preview validation and traffic/VPN behavior NOT PERFORMED.
- **Independently audited:** NOT PERFORMED.
- **Owner-accepted:** NOT ACCEPTED.
- **Phase 6:** NOT ACCEPTED.

## 10. Evidence

Task evidence is outside the repository in `/home/user/work/task258-work/`:

- `manifest2.json`, `postinstall-hashes2.log`, `postinstall-state2.log`, `post-remove2.log`, `remove2.log`, `remove-dryrun2.log`, `install2.log`, `install-dryrun2.log`, `start2.log`, `stop-final.log`, `final-state.log`, `router-tmp-cleanup.log`, `session-destroy.log`.
- `browser-geo-final.log`, `browser-builder-final.log`, `browser-invalid-upload-final.log`, `geo_results.json`, `builder_results.json`, `screens/01..09-*.png`.
- Synthetic fixture generator and generated fixtures under `fixtures/` (not committed; removed from router data by UI cleanup).

No credentials, session IDs, router address, subscription URLs, UUIDs, VPS addresses or device identifiers are recorded in this report.
