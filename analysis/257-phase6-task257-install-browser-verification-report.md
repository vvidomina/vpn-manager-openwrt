# Task 257 — Test Build 20261231T115218Z-266cda6 install and browser verification report

## 1. Result

Task 257 installed the verified Task 256-R1 ARM64 Test Build on the Xiaomi AX3000T and attempted the server-independent GeoData and Routing Profile Builder checks in real Chrome.

**Result: BLOCKED in browser verification by a real Profiles/GeoData page render defect.** The LuCI page `/cgi-bin/luci/admin/services/vpnmanager/profiles` returns HTTP 200 but does not render: the UI shows `TypeError — Cannot set properties of undefined (setting 'input')` and keeps `Loading view…`. The Overview page loads normally with no errors. The test build remains installed. No production code was edited or patched in this verification task.

- Workspace: WSL2 `/home/user/work/vpn-manager-openwrt`, branch `work`, baseline `4bdfad1a15ebc33363ebdc3b15f820390ce90250`.
- Installed build: `20261231T115218Z-266cda6`, version `0.2.0-lifecycle`, source commit `266cda65aa05df15801b44cadb38a3bb928eeed7`.
- Installer: `tools/test-install.sh`; manifest `/etc/vpnmanager-test/manifest.json` status `installed`, mode `0600`, uid/gid 0.
- Owner authorization: start only `vpnmand` for UI verification (VPN intent disabled, no Xray, no interception), then stop it afterwards.
- Cleanup: `vpnmand` stopped (inactive, status rc 3), no VPN Manager/Xray process, temporary rpcd session destroyed, router `/tmp` staging removed, Windows browser temp removed.
- Not performed: VPN/traffic test, activation, firewall/routing/DNS change, flow-offload change, reboot, package removal, `main` change, production-code edit.

## 2. Pre-install and install

Pre-install state: OpenWrt 25.12.6 r33311-981c978eff, AX3000T (aarch64); no VPN Manager package, files, processes, `/etc/vpnmanager` or `/usr/share/xray`; only `inet fw4` nftables table; default IP rules; flow-offload UCI keys unset.

The `build/task256-r1-test` artifact hashes matched the Task 256-R1 report (manifest, `vpnmand`, `xray`, `vpmtestctl`). Dry-run install exited 0 (17 files, GeoData preservation message). Real install exited 0:

- All 17 installed files matched manifest SHA-256, mode, uid and gid.
- `/usr/libexec/vpnmanager/vpmtestctl validate-manifest /etc/vpnmanager-test/manifest.json` exited 0.
- No `/etc/rc.d` links; `/etc/init.d/vpnmanager enabled` returned 1. Autostart stayed disabled.
- No VPN Manager/Xray process and no interception after install.

Evidence is outside the repository in `/home/user/work/task257-work/` (`install.log`, `install-dryrun.log`, `manifest.json`, `postinstall-hashes.log`, `postinstall-state.log`, `cleanup.log`, `final_check.log`, `api_readonly.log`, `stack.log`, `overview.log`, `screens/`).

## 3. Management daemon and inactive state

After owner authorization, `/etc/init.d/vpnmanager start` exited 0 and registered 13 vpnmanager ubus objects with `intent=disabled`. No Xray process, listener, nftables table, IP rule or route was added. Starting the daemon created default `/etc/vpnmanager` files (`settings.json` with intent disabled, built-in profiles `Restricted` and `Default`, devices, candidate/last-good/tx directories) and an empty `/usr/share/xray`. No `/etc/vpnmanager/geodata.json` and no separate GeoData directory were created.

Logs record `intent=disabled: xray is not started` and later `daemon stopped`. After stop: service inactive (status rc 3), no `vpnmand`/`xray` processes, nftables only `inet fw4`, default IP rules/routes, flow-offload UCI keys unset, no Xray/proxy listener, no autostart links.

Observation: starting the daemon created the empty shared `/usr/share/xray` directory via `ensureSystemLocked`; it held no GeoData files. This is not a separate GeoData directory and no asset was fabricated.

## 4. Browser verification in real Chrome

Browser: real Chrome `159.0.8154.113` headless on Windows with a fresh temporary profile. Authentication used a temporary rpcd session with per-method ubus grants, the three installed VPN Manager access groups, and token/username set. Session ID and router credentials are not recorded here.

### 4.1 Profiles/GeoData page failure (blocking defect)

- URL: `http://<router>/cgi-bin/luci/admin/services/vpnmanager/profiles`
- HTTP status 200; title `OpenWrt | Профили`; no login form.
- Page body: LuCI error banner `TypeError — Cannot set properties of undefined (setting 'input')`; view contains `Loading view…`.
- Chrome page error stack:
  `TypeError: Cannot set properties of undefined (setting 'input')`
  `at render (http://<router>/luci-static/resources/view/vpnmanager/profiles.js?v=26.320.60423~5331286-1798642386:540:25)`
- Cause: `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` assigns handlers through `.attrs` on elements returned by LuCI `E()` (16 places, lines 407–564 and 1023–1026). In real LuCI 25.12, `E()` is `L.dom.create(...)` and returns a normal DOM element with no `.attrs` property (`/www/luci-static/resources/cbi.js:127`). The first executed assignment is line 540, `nameInput.attrs.input = readVisualProfile`, which throws and aborts the whole render.
- The host Node stub in `tools/luci/rpc-sandbox.js` exposes a synthetic `.attrs` object for assertions and even comments (lines 135–138) that real LuCI `E()` has no `.attrs` property. Its host checks therefore did not catch this browser-only failure. Task 253's report explicitly listed browser rendering as not exercised.
- Screenshot: `/home/user/work/task257-work/screens/profiles-typeerror.png`.

Impact: the view renders neither GeoData controls nor the Routing Profile Builder. The following required browser checks could not run: initial GeoData state/stale-text check; local `geoip.dat` upload through the UI and owned `/usr/share/xray/ovpnmngr_geoip_<id>.dat` publication, registry update, no foreign adoption and no automatic Download; Builder create/add/edit/remove rules, invalid port and missing-category errors, JSON edit, save/reopen/edit/save, ordering/revision/GeoData references; generated Xray config preview control check; pinned Xray v26.11.9 structural validation of representative Builder output (no representative output exists through the UI). No UI action was performed on the broken page; no `geodata_upload_*` or `geodata_download` call was issued.

### 4.2 Overview page control check

`http://<router>/cgi-bin/luci/admin/services/vpnmanager/overview` returned HTTP 200 and rendered: `VPN Manager: состояние`, `DISABLED_BY_USER`, `intent=disabled`, Xray process stopped, applied configuration none, flow offload off, transaction idle. No console errors, page errors or failed requests. Start/Apply buttons were not clicked. Screenshot: `/home/user/work/task257-work/screens/overview.png`.

This isolates the failure to the Profiles/GeoData view, not to authentication, LuCI transport or the router environment.

### 4.3 Read-only backend state

Authenticated read-only ubus calls (no mutation): `vpnmanager status` gave `DISABLED_BY_USER`, `intent=disabled`, `process.running=false`, `pid=0`. `vpnmanager.profiles geodata_list` returned two URL-only system datasets (`system_geoip` file `ovpnmngr_geoip_system_geoip.dat`, `system_geosite` file `ovpnmngr_geosite_system_geosite.dat`), `available=false`, `download_state=url_registered`, `update_configured=false`, empty `assets` updater list, and no `geodata.json` on disk. `vpnmanager.profiles list` returned built-ins `prf_restricted` and `prf_default`, revision 1, no assignments/active/applied profile. `vpnmanager.servers list` returned total 0.

This matches the intended “initial datasets unavailable, no seed fabrication, no automatic Download” backend state, but the browser UI cannot display or operate it because of the render defect.

## 5. Final state and cleanup

- Test build remains installed; manifest validates; no uninstall/removal.
- `vpnmand` stopped; autostart disabled; no Xray process, VPN interception, nftables VPN table, IP rule or route.
- `/etc/vpnmanager` default data from daemon remains; `/usr/share/xray` is empty; no `/etc/vpnmanager/geodata.json`.
- Temporary session destroyed; temporary router `/tmp` staging and Windows browser temp removed; local session ID files removed or redacted.
- This report is the only committed change in this task.

## 6. Required correction before repeat

Fix the Profiles/GeoData view to attach handlers with DOM properties/events (for example `addEventListener`/`oninput` or LuCI's supported event API) instead of the non-existent `element.attrs` object, and make the host browser-style check reject `.attrs` usage on `E()` elements. After a new verified Test Build, repeat Task 257 browser scenarios from the beginning. Do not treat this report as acceptance of the browser behavior.

## 7. Statuses

- **Installed:** PASS — Test Build `20261231T115218Z-266cda6` installed through `tools/test-install.sh`; 17 files match manifest; manifest validation exit 0; autostart disabled.
- **Router-tested:** PARTIAL — pre-install, install, inactive state and authorized vpnmand start/stop verified; GeoData/Builder lifecycle and generated-config checks blocked by the browser defect.
- **Browser-tested:** FAIL — real Chrome loads Overview (HTTP 200, no errors) but Profiles/GeoData page fails to render with `TypeError: Cannot set properties of undefined (setting 'input')` at `profiles.js:540`; GeoData and Builder browser scenarios not completed.
- **Hardware-tested:** FAIL (INCOMPLETE) — install and inactive-state checks pass; browser-dependent hardware verification blocked; no traffic/VPN connection test authorized or performed.
- **Independently audited:** NOT PERFORMED.
- **Owner-accepted:** NOT ACCEPTED.
- **Phase 6:** NOT ACCEPTED.

READY FOR CORRECTION BEFORE FURTHER TASK 257 BROWSER VERIFICATION
