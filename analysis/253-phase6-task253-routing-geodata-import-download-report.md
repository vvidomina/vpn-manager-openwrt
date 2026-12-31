# Task 253 — Phase 6 Matcher Semantics, GeoData Downloads and HAPP/JSON Builder Import Report

Date: 2026-12-31
Status: implemented and host-tested for the representable parts; M-01 suffix+GeoSite for categories with regex/substr entries remains a concrete pinned-Xray limitation and is rejected, not approximated. No router operation, installation, service restart, UCI/firewall/routing/DNS change, traffic test, independent audit or owner acceptance was performed. Phase 6 remains NOT ACCEPTED.

## 1. Baseline

- Repository: `vvidomina/vpn-manager-openwrt`; branch `work`; task workspace baseline HEAD `80288d9a4a325c4a1e6e8cfd651575037f90988b` (`docs: record Phase 6 Task 252 routing semantics report`). Task 253 implementation/report commit: `ca4b967edd53ee23b6c4efb6a66075c2a82e2a93`.
- Task 252 code and report are present in `work`; `main` was not changed (`4ce3471c5468049f7b92ef388629e0520783b4af` at Task 252 baseline).
- Remote `work` had owner commit `4f485e9` (`docs: require per-task workspace verification`, `AGENTS.md` only), which is newer than the task workspace baseline. After the Task 253 commit it was fetched and merged with `git merge --no-edit origin/work` as merge commit `ef3575b` so the push remains a normal fast-forward; no Task 253 task change edited `AGENTS.md`. `tools/build-test.sh` was not changed. No reset, rebase, amend or force-push was used.
- The Windows checkout was not used for task edits because it does not contain Task 252; host Linux verification is needed for the pinned Xray runtime test. All work was kept under `/home/user/work`; disposable test data and logs were kept under `/tmp` or the Windows temp copy used only for Node checks.

## 2. Changed files and design decisions

- `internal/profiles/geodata_compile.go`, `internal/profiles/model.go`, `internal/profiles/profiles.go`:
  - Added `GeoDataResolver` and `CompileWith(ctx, resolver)`; `Compile()` remains the no-resolver path and rejects data-dependent intersections that need category contents.
  - Exact-domain AND GeoSite is evaluated against finite exact domains using pinned Xray entry semantics (`full`, `domain`, `regex`, `substr`).
  - Domain-suffix AND GeoSite is exact for categories containing only `full`/`domain` entries and emits finite exact/suffix intersections. Categories with `regex`/`substr` entries are rejected with validation errors instead of approximated.
  - IPv4/CIDR AND GeoIP is the finite IPv4 CIDR intersection; reverse-match categories are rejected.
  - Exact-domain AND domain-suffix reduction is preserved (including case-insensitive suffix matching and empty-intersection rule elision).
  - Ports, actions, rule order, default action and `domainStrategy` remain unchanged on the same compiled rule.
  - Profile Manager compiles stored profiles with the shared GeoData resolver.
- `internal/geodata/entries.go`:
  - Parses native GeoSite domain entries (`full`, `domain`, `regex`, `substr`) and GeoIP CIDR/reverse entries without linking Xray; caches by file size/modtime and category; validates category presence and local file regularity/size.
  - Implements `GeoSiteEntries` and `GeoIPPrefixes` for `internal/profiles`.
- `internal/geodata/download.go`, `internal/geodata/geodata.go`, `internal/geodata/library.go`, `internal/geodata/upload.go`, `internal/geodata/register.go`:
  - Added explicit `Library.Download(ctx, id)` using Go standard-library `net/http` with custom transport/timeouts/redirect checks, TLS verification left at secure defaults, public-host URL validation, 64 MiB limit, 5-redirect bound and no URL/query logging.
  - Download writes to a temporary file in the library directory, validates/decompresses through the shared `normalizeGeoData` path, and publishes atomically through the same `publishUploadLocked` commit path as local import.
  - Failed, interrupted, oversized, timed-out, invalid or TLS-rejected downloads preserve the previous valid file and registry metadata, remove temporary files and report `download_state: failed` with a safe error.
  - `download_state` distinguishes `url_registered`, `downloading`, `failed`, `ready` and `unavailable`; registration is never treated as installation.
  - Shared publication now stores raw decompressed `.dat` bytes for `.dat.gz` input, so downloaded/imported gzip assets are actually readable by Xray.
  - `RegisterURL` rejects registration during an active download and clears an old failed state on successful re-registration.
- `internal/engine/engine.go`, `internal/engine/candidate_apply.go`, `internal/api/profiles.go`:
  - Engine/profile apply/candidate compile use `CompileWith` with the shared domain resolver.
  - API `happ_preview`/`happ_import` accept either `link` (HAPP URI) or `provider_json`/`json` (raw provider JSON), never both; outputs include `input_format`, `complete`, `deferred_phase7` and download state fields.
  - API `geodata_download` calls the explicit library download only; preview/import/apply never trigger it.
  - Pending GeoData next action now points to explicit Download or local `.dat` import.
- `internal/happ/import.go`, `internal/happ/sources.go`:
  - Refactored to one common normalized `parseReport` path with two adapters: `ParseLink` (Base64 HAPP URI) and `ParseJSON` (provider JSON object).
  - Strict JSON object parsing rejects malformed input, wrong field types, `null` where a string/list/boolean is required, and trailing or malformed JSON.
  - `Geoipurl`/`Geositeurl` field reports include the source URL and explicit confirmation text; every supported URL source (including canonical RoscomVPN) sets `RequiresConfirmation=true`. No download occurs during preview, import or save.
  - Deferred Phase 7 DNS fields are listed in `deferred_phase7`; unsupported fields remain in `unsupported`; `complete` is false when unsupported/deferred fields or missing RouteOrder prevent a complete field import.
- `internal/ubus/registry.go`, `internal/ubus/registry_test.go`, `internal/ubus/sessionauth_test.go`, `luci/acl.d/luci-app-vpnmanager.json`:
  - Added optional `provider_json`/`json` args to `happ_preview`/`happ_import`, added `geodata_download` control method/ACL, updated registry counts/signatures.
- `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`, `tools/luci/check-routing-editor.js`:
  - Builder accepts HAPP URI or raw provider JSON in one input; preview before import; displays deferred/unsupported fields, source URLs, pending GeoData and incomplete import warnings; requires explicit URL confirmation.
  - GeoData table adds explicit Download/Retry button, in-progress/failed/URL-only states and failure text; description states imports/previews/Apply do not download. Download success does not Apply or restart Xray.
  - Node routing editor check covers JSON input, HAPP input, URL confirmation, pending diagnostics, explicit Download call and existing visual/JSON editor behavior.
- Tests added/updated:
  - `internal/profiles/profiles_test.go`: fake resolver intersections (all GeoSite entry types for exact membership, full/domain suffix intersection, boundary/empty intersections, IP/CIDR intersection, reverse/error paths, ports/order/action).
  - `internal/geodata/intersections_download_test.go`: real pinned embedded-asset resolver tests with selected categories; explicit-only download, shared publication/updater listing, gzip publication, all failure preservation cases, TLS verification, local TLS success, timeout, redirects, interruption, size limit, concurrent in-progress state.
  - `internal/happ/import_test.go`: provider JSON/HAPP normalized parity, deferred Phase 7 and unsupported visibility, strict malformed/type/trailing rejection, updated canonical confirmation policy.
  - `internal/api/task253_test.go`: provider JSON preview/confirmation/HAPP parity, API rejection paths, API download argument errors.
  - `internal/xray/geodata_runtime_test.go`: real pinned asset `-test` acceptance and missing category rejection; host Xray runtime behavior for exact+GeoSite, suffix+GeoSite, IP+GeoIP, ports, first-match order, default direct and action compilation.
  - `internal/api/profiles_strict_test.go`, `internal/happ/import_test.go`: updated existing expectations for mandatory URL confirmation.

## 3. M-01 status by combination

### Exact domain AND GeoSite — implemented and host-tested

- Implemented for all real GeoSite entry types by evaluating the finite exact-domain list against category entries with pinned Xray semantics:
  - `full`: exact host equality.
  - `domain`: host equals suffix or ends with `.<suffix>` (apex included).
  - `substr`: case-insensitive substring membership on the lowercased host.
  - `regex`: Go `regexp` (pinned Xray uses Go regexp) on the lowercased host; invalid regex entries are skipped as pinned Xray does.
- The rule is emitted with only the matching exact domains; the GeoSite matcher is removed. Empty intersections omit the rule. This is an exact finite intersection, not OR approximation.
- Real pinned test category `CAVPORN` (domain + regex entries) verified `cavporn.com` and regex-matching `cav102.com` are kept and `not-cav.example` is removed. Host Xray runtime verified matching block and non-matching/port-mismatch direct behavior.
- Status: **implemented, host-tested**.

### Domain suffix AND GeoSite — implemented exactly for full/domain categories; concrete blocker for regex/substr categories

- For categories whose entries are only `full` or `domain`, the intersection is represented exactly as finite exact/full/suffix matchers:
  - `full` entry is kept as exact when it matches a rule suffix.
  - `domain` entry and rule suffix combine to the more specific suffix (or exact/full when the category entry is more specific).
  - Empty intersections omit the rule.
- Real pinned tests:
  - `0X0`: `domain 0x0.st`; rule suffix `0x0.st` emits suffix `0x0.st`; runtime `sub.0x0.st` blocks and `not0x0.st` remains direct.
  - `CHINAPOWER`: `full chinapower.csis.org`; rule suffix `csis.org` emits exact `chinapower.csis.org`; runtime exact host blocks and subdomain `sub.chinapower.csis.org` remains direct (proves full-vs-suffix boundary).
- **Unrepresentable case from real pinned assets:** `geosite.dat` has 1,584 categories / 374,876 entries: 366,969 `domain`, 7,500 `full`, 397 `regex`, 10 `substr`. 47 categories contain `regex` entries and 2 contain `substr` entries (including `CN`, `GOOGLE`, `PRIVATE`, and `CATEGORY-ADS-ALL` among the regex categories). A category with a regex/substr entry can match an unbounded set of hosts outside any finite exact/full expansion and outside a finite suffix intersection. Pinned Xray v26.11.9 has one flat domain matcher list per rule, whose entries are ORed; it cannot express `(rule suffix) AND (category regex/substr)` in one rule, and splitting or evaluating regex into a finite set would be an approximation or require a new regex/automata intersection engine.
- The implementation therefore **rejects** suffix+GeoSite for any category containing `regex` or `substr` entries with a validation error naming the entry type and category. It does not broaden the match set. Real test `GOOGLE` (988 entries: 861 domain, 125 full, 2 regex) is rejected.
- Smallest viable alternatives requiring owner decision:
  1. Keep rejection for categories with regex/substr and support suffix+GeoSite only for pure full/domain categories (current behavior; no weakening).
  2. Approve a bounded compile-time regex/automata intersection or an explicit restricted-category policy, with proof of exact equivalence and resource bounds; no such framework was added in this task.
  3. Approve a fork/custom engine or changed upstream Xray; this conflicts with the approved unmodified pinned Xray requirement.
- Status: **partially implemented / host-tested for pure full/domain categories; unresolved exact-representation blocker for real regex/substr categories. M-01 is NOT complete.**

### IPv4/CIDR AND GeoIP — implemented and host-tested

- For finite IPv4/CIDR rule values and a GeoIP category, emits the exact IPv4 prefix intersections (longest contained/overlapping prefix; empty rules omitted), preserving other conditions and order.
- Real pinned `geoip.dat` test: 22 categories, 0 reverse categories; `PRIVATE` contains `10.0.0.0/8`, `127.0.0.0/8`, etc. `127.0.0.0/8` AND `PRIVATE` yields `127.0.0.0/8`; `10.0.0.0/7` AND `PRIVATE` yields `10.0.0.0/8`; `8.8.8.8/32` yields empty and omits the rule; reverse categories are rejected.
- Host Xray runtime verified `127.0.0.1` blocks under the intersection while `10.0.0.1` remains direct, proving the intersection did not broaden to the whole PRIVATE GeoIP category.
- IPv6 inputs remain out of Phase 6 scope and are rejected by profile validation (real asset had no reverse categories).
- Status: **implemented, host-tested** for supported IPv4/CIDR; overall M-01 remains unresolved for the suffix+GeoSite regex/substr case above.

### Preserved exact-domain AND suffix and rule semantics

- Existing exact+suffix reduction remains in place and still passes unit/compiler/runtime tests.
- First-match order, ports, actions, default action and `domainStrategy` are preserved; runtime tests prove exact+GeoSite block rule order beats a later direct rule, port mismatch falls through, and unmatched hosts use default direct. Compiler tests retain AsIs/IPIfNonMatch/IPOnDemand pass-through and action mapping.

## 4. Pinned Xray and real GeoData evidence

### Xray source and test-only host binary

- Source: exact upstream `XTLS/Xray-core` tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`; source archive SHA-256 `d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d`, size 1,318,102 bytes.
- Verified source semantics:
  - `infra/conf/router.go`: one `domain` field/list and one `ip` field/list per flat rule.
  - `common/geodata/rule_parser.go`: `full:`, `domain:`, `regexp:`, `keyword:` and `geosite:`/`geoip:`/`ext:` all feed the same per-type list; IP CIDR and `geoip:` feed one IP list; reverse `!` is parsed.
  - `common/geodata/domain_matcher.go` and `strmatcher/matchers.go`: one matcher ORs all domain rules; Full is exact, Domain matches suffix + apex, Substr is case-insensitive contains, Regex is Go regexp; router lowercases the host.
  - `app/router/condition.go`/`config.go`: domain and IP conditions are separate conditions ANDed by `ConditionChan`.
  - `common/geodata/geodat_loader.go`/proto: GeoSite entry types and GeoIP CIDR/reverse fields used by our parser.
- Test-only host x86_64 binary built from the pinned source (not shipped, not a product binary):
  `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /home/user/work/task253-work/bin/xray-host ./main`
- `xray-host version` output: `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`.
- No QEMU, fork, patch, second engine or custom runtime matcher was added. The ARM64 pinned binary was not executed on the x86_64 host.

### Real GeoData assets

- Upstream: `XTLS/Xray-rules-dat`, release `20261230232635`, commit `0f8082e3b11bbe8ee65f26de86cbd2e0d510c983`.
- Packaged embedded assets and observed hashes:
  - `geoip.dat.gz` SHA-256 `90609d28b456682be630b0276b4d3ad363a0bb028b61177fc3928b8d82821358`; decompressed `geoip.dat` SHA-256 `f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3`; 22 categories; 0 reverse categories.
  - `geosite.dat.gz` SHA-256 `7a492913fccf2a1674832d57b013eaad09cd7b2f520b7db3debbe261a30e29a7`; decompressed `geosite.dat` SHA-256 `e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46`; 1,584 categories; 374,876 entries; types as listed above.
- Categories selected for deterministic tests: `CAVPORN`, `0X0`, `CHINAPOWER`, `GOOGLE`, `PRIVATE`; all exist in the pinned assets. Real-asset resolver tests are in `internal/geodata/intersections_download_test.go`; runtime asset acceptance and matching are in `internal/xray/geodata_runtime_test.go`.

### Runtime vs source/parser/compiler evidence

- **Runtime exercised:** yes, on the test-only host x86_64 Xray v26.11.9 binary with the real pinned assets.
  - `TestRealPinnedAssetsAcceptedByHostXray` ran `xray run -test` against a generated config referencing `geosite:CAVPORN`, `geosite:0X0`, `geosite:CHINAPOWER`, `geosite:GOOGLE`, `geoip:PRIVATE`; result `Configuration OK.` verified. Replacing a category with `NO_SUCH_CATEGORY` was rejected by the real asset loader (`failed to check code`).
  - `TestHostXrayExactIntersectionsRuntimeBehavior` ran a loopback HTTP proxy with local backend redirect; generated config (including native GeoData updater block) first passed `xray run -test`; runtime was transformed only for test-only inbound/outbound/service plumbing and a local Observatory probe URL, keeping compiled routing rules, strategy and assets. Verified:
    - exact+GeoSite member `cav102.com` blocks; non-member `not-cav.example` is direct; later direct rule does not override earlier block; port mismatch falls through to direct;
    - suffix+GeoSite `sub.0x0.st` blocks, lookalike boundary `not0x0.st` is direct;
    - full entry `chinapower.csis.org` blocks exact host, subdomain `sub.chinapower.csis.org` is direct;
    - IP+GeoIP blocks `127.0.0.1`, leaves `10.0.0.1` direct (does not broaden to all PRIVATE); empty intersection does not block;
    - unmatched host uses default direct action.
- **Parser/compiler/unit evidence:** Go tests for category parsing, exact intersections, generated configs, strict JSON parsing, registry/ACL, rollback and download failures all passed.
- **Not exercised:** target OpenWrt ARM64 Xray binary, router-side download, router-side traffic, real browser rendering. No traffic test or router operation was performed.

## 5. HAPP URI and provider JSON import

- One normalized path: `ParseLink` decodes/validates HAPP Base64 + JSON object and calls `parseReport`; `ParseJSON` validates raw JSON object and calls the same `parseReport`. `internal/profiles` remains the only normalized model; `internal/happ` owns format parsing.
- Field mapping:
  - `Name` -> normalized profile name (default `HAPP import` / `Provider JSON import` with attention note if missing/empty).
  - `GlobalProxy` -> `global_proxy` or `global_direct` mode and matching explicit default action; `"true"`/`"false"` strings accepted as HAPP quirks.
  - `RouteOrder` -> one of the six group permutations; expanded in declared group order; explicit user override supported; missing/unrecognized order prevents rule expansion and requires explicit order.
  - `DomainStrategy` -> preserved `AsIs`, `IPIfNonMatch` or `IPOnDemand`; missing defaults to `IPIfNonMatch` with attention; unsupported values rejected.
  - `DirectSites`, `DirectIp`, `ProxySites`, `ProxyIp`, `BlockSites`, `BlockIp` -> ordered DIRECT/PROXY/BLOCK rules; supported site forms `full:`, `domain:`, `geosite:`; IP forms IPv4/CIDR and `geoip:`; IPv6 and unsupported matcher forms rejected clearly.
  - `Geoipurl`, `Geositeurl` -> stable shared-library dataset IDs (`happ_geoip_<hash>` / `happ_geosite_<hash>`) and `Source` metadata; URL field reports include the URL; every supported URL requires explicit confirmation before registration; registration is metadata only and never downloads.
  - `LastUpdated` -> metadata only; wrong type rejected.
  - Deferred Phase 7 fields: `RemoteDNSType`, `RemoteDNSDomain`, `RemoteDNSIP`, `DomesticDNSType`, `DomesticDNSDomain`, `DomesticDNSIP`, `DnsHosts`, `FakeDNS` -> listed in `fields` as `deferred_phase7` and in top-level `deferred_phase7`; never applied.
  - Unsupported fields: `UseChunkFiles` and unknown/provider-specific fields (including Mihomo/sing-box fields) are listed in `unsupported` and reported; they are never silently dropped. `complete` is false when unsupported/deferred fields remain.
- Preview before commit: `happ_preview` parses only and returns diagnostics/sources/profile without saving or registering; `happ_import` without required RouteOrder/confirmation returns explicit requirements; `happ_import` with `confirm_urls=true` registers confirmed sources then saves profile. Tests verify unconfirmed import saves/registers nothing.
- RoscomVPN `DEFAULT.JSON` structure tested with `Name`, `GlobalProxy`, `RouteOrder`, `DomainStrategy`, site/IP lists, GeoData URLs, DNS fields, `DnsHosts`, `FakeDNS` and unknown field; normalized profile is deep-equal to the equivalent HAPP link profile. Malformed JSON, wrong types, `null`, trailing JSON/garbage and both `link`+`provider_json` are rejected.
- Existing normalized VPN Manager profile visual/JSON editor remains in place and covered by existing plus updated LuCI checks.

## 6. Explicit GeoData Download

- **Mechanism decision:** inspected OpenWrt 25.12.6 target default packages/SDK and `uclient-fetch` source. The default target provides `uclient-fetch` as `/usr/bin/wget` (alternative), with `-O`, `-q`, `-T/--timeout`, `--ca-certificate`; redirects are hard-coded below 10 and there is no maximum-download-size option. GNU wget is optional. Because the default target `wget` cannot enforce the required bounded size consistently with the library limit, the implementation uses the smallest existing/native mechanism: Go standard-library `net/http` inside the daemon, with no new dependency, service, daemon, cron or scheduler.
- **URL/TLS/limits:** validates registered URL and every redirect target with `ValidateSourceURL` (HTTPS only, public DNS host, no credentials/query/fragment/loopback/local hosts); default Go TLS verification is preserved; context and client timeout (default 60 s); at most 5 redirects; rejects non-200 responses; checks `Content-Length` and streams with a 64 MiB cap; rejects interrupted/short transfers; errors never include source URL/query values; success/failure logs contain dataset ID and bytes only.
- **Validation and atomic publication:** downloads to a same-directory temporary file `.download-*.tmp`; reads and validates via the shared `normalizeGeoData`/category parser; decompresses `.dat.gz` to raw `.dat`; publishes through the same backup/rename/registry commit path as upload import; removes temporary files on all paths. A failed replacement leaves the previous valid file, categories, registry entry, updater configuration and availability unchanged. On success, registry and file availability agree, the source URL remains, `UpdateConfigured` is true and every profile uses the shared dataset by ID/category.
- **States and UI:** view/API expose `download_state` (`url_registered`, `downloading`, `failed`, `ready`, `unavailable`) and safe `download_error`; UI shows Download/Retry, in-progress/failed text, and warns that Download does not Apply or restart Xray. A second concurrent Download for the same dataset returns conflict; Delete/RegisterURL reject active downloads.
- **No automatic network activity:** library tests count transport calls and verify RegisterURL/List/Get/reference validation make zero calls; preview/import only parse and register metadata after confirmation; Apply only validates/compiles. Network activity starts only in the explicit `Download` method called by the UI button/API.
- **Native updater compatibility:** native Xray geodata configuration remains `@every 24h`, outbound `direct`; only URL-backed datasets with an available local `.dat` appear in updater assets. No custom updater, forced-update API, cron or second controller was added.
- **Known limitation:** exact intersection expansion snapshots category contents at profile compile time. Native updater changes to `geosite.dat` update direct `geosite:` references, but rules already expanded from an intersection need profile recompile/re-apply to reflect new category contents. This must be documented for operators; no automatic recompile was added.
- **Tests:** successful explicit download, gzip decompression, shared reference/updater/compile use, HTTP error, invalid data, interrupted body, size limit, timeout, redirect rejection/limit, untrusted TLS, local TLS HTTPS success, concurrent in-progress conflict and registry/file preservation after failures. Router-side Download was not tested (unauthorized).

## 7. Task 252 rollback preservation

- The Task 252 field-level rollback correction is unchanged. `TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply` still exists in `internal/api/profile_apply_test.go` and passed in this task; it removes only the rejected staged `active_profile_id`, preserves concurrent unrelated candidate edits and allows later Apply to publish the preserved candidate.

## 8. Commands and results

Environment: WSL2 Ubuntu 24.04, Go 1.27.5, x86_64 host; Windows Node v26.13.1 on a temp copy of `luci` + `tools/luci` (Windows Node cannot run directly on the WSL UNC path). Host Xray test binary at `/home/user/work/task253-work/bin/xray-host` built from pinned source (test-only).

- `go build ./...` — **PASS** (`BUILD_OK`).
- `go vet ./...` — **PASS** (`VET_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./internal/profiles ./internal/geodata ./internal/happ ./internal/xray ./internal/api ./internal/engine ./internal/ubus` — **PASS** (`FOCUSED_OK`; all 7 packages `ok`).
- `go test -count=1 ./internal/api -run TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply -v` — **PASS** (`ROLLBACK_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test ./...` — all packages pass except the 3 known environment-dependent `cmd/vpnmand` policy-preflight tests in unprivileged WSL: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown` (`VM_ERR_CAPABILITY: policy.preflight: interface br-lan probe failed; br_netfilter enabled; nft permission denied`). These match the Task 251/252 baseline; `cmd/vpnmand` was not changed.
- `node --check luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` equivalent JS syntax is covered by the Node checks; `check-routing-editor`, `check-ui-hygiene`, `check-rpc-errors`, `check-rpc-contract` — **PASS** (`RC=0` each on the copied tree).
- `git diff --check` — **PASS**; changed/untracked files inspected for secrets before commit (dummy test UUID/public key fixtures only; no real VPS IP, credential, subscription URL or secret found).
- Known pre-existing `check-artifacts` baseline failures (2 allowlist-function checks because unchanged `tools/build-test.sh`/`tools/common.sh` lack functions expected by the unchanged check) were not rerun in this task; no artifact script was changed.

## 9. Build and verification statuses

- **Implemented:** yes for exact-domain AND GeoSite (all entry types), suffix AND GeoSite for pure full/domain categories (with explicit rejection of regex/substr categories), IPv4/CIDR AND GeoIP (reverse rejected), preserved exact+suffix reduction, unified HAPP/provider JSON import, explicit confirmation, explicit GeoData Download with shared validation/atomic publication/UI/API, and Task 252 rollback preservation. **Not fully implemented:** M-01 suffix AND GeoSite for real categories containing regex/substr entries remains blocked on an owner decision; no approximation was added.
- **Host-tested:** yes for the implemented paths, as listed above; host Xray runtime behavior was exercised with the pinned source build and real assets. Router-side download/traffic and browser rendering were not tested.
- **Built (ARM64 Test Build):** **no**. The existing approved `tools/build-test.sh` workflow was not run because the unresolved M-01 suffix+GeoSite regex/substr blocker requires an owner decision before the implementation is complete/ready; no build identity is claimed. The test-only x86_64 host Xray binary was built for verification and is not a product artifact. No build script was modified.
- **Independently audited:** no.
- **Hardware-tested:** no.
- **Owner-accepted:** no. Phase 6 remains NOT ACCEPTED.

## 10. Unverified behavior and owner decision required

- M-01 suffix+GeoSite cannot be exact for categories with `regex` or `substr` entries without an approved change in matching approach; 47 regex categories and 2 substr categories exist in the pinned real `geosite.dat`. This task rejects them rather than weakening semantics. Owner decision is required among the alternatives in §3.
- Expanded intersection rules snapshot category contents at compile time; native updater refreshes require profile recompile/re-apply. Direct GeoData references keep native updater behavior.
- No router operation, installation, activation, service restart, UCI/firewall/routing/DNS change, router-side download test or traffic test was performed. No ARM64 Test Build was produced. Browser UI was not visually inspected; only Node stub checks ran.
