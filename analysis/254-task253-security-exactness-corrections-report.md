# Task 254 — Task 253 Security and Exactness Corrections Report

Date: 2026-12-31
Status: **READY FOR INDEPENDENT REVIEW**. Implementation and focused/affected tests are complete for the approved Task 254 scope. Independent audit: **NOT PERFORMED**. Hardware/target test: **NOT PERFORMED**. Owner acceptance: **NOT ACCEPTED**. Phase 6: **NOT ACCEPTED**.

## 1. Baseline and scope control

- Repository: `vvidomina/vpn-manager-openwrt`; task workspace: `/home/user/work/vpn-manager-openwrt` (WSL2 Ubuntu 24.04).
- Confirmed starting baseline before edits: branch `work`, HEAD `0ccca5db931453b637ce14ed0c81c8dd70d9d193` (`docs: record Task 253 baseline merge`), clean working tree, current `AGENTS.md` SHA-256 `bb78d3fdc85571146a53a9b90ee8ecc60046c09b88a08bd88f5bbf56da811c36`.
- Baseline `main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). Baseline `origin/work`: `0ccca5d` (no remote drift before this task).
- `tools/build-test.sh` SHA-256 `2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221` (unchanged).
- Implementation/test commit: `69d178985f34cf527429782a3ab29676f375acf5` (`fix: harden GeoData download and exact matcher coverage`). This report and the ROADMAP entry are committed separately after the build so the Test Build identity refers to the clean implementation commit.
- Windows workspace was not used for edits, synchronization, branch operations or builds; all task work and commits were in the WSL repository. No router operation, installation, activation, service restart, UCI/firewall/routing/DNS change, reboot, configuration change or traffic test was performed. No changes were made to `main`, `AGENTS.md` or `tools/build-test.sh`.

## 2. Changes made

### 2.1 GeoData Download SSRF hardening (`internal/geodata/download.go`)

- Removed the caller-supplied arbitrary `Options.HTTPTransport` download path. The downloader now constructs a fixed `net/http.Transport` with:
  - `Proxy: nil`, so `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY` and related environment proxy settings cannot redirect the peer away from the validated destination;
  - `DialContext` implemented by `downloadDialer`;
  - secure TLS defaults, with only `RootCAs` exposed as the existing local test seam (`InsecureSkipVerify` and explicit `ServerName` are not set).
- Before every new connection, `downloadDialer` splits the destination host and port, rejects literal-IP URL hosts, resolves the DNS name immediately before dialing (`net.DefaultResolver.LookupNetIP`, or the local test resolver seam), and rejects the host if:
  - resolution fails or returns no addresses;
  - any answer is invalid, zoned, non-global-unicast, private, loopback, link-local, multicast, unspecified, or in a blocked special-purpose prefix.
- A single forbidden answer rejects the whole answer set; a public answer is never selected while a forbidden answer is ignored. The dialer then dials only the validated IP literals (`net.JoinHostPort(addr.String(), port)`), so DNS is not re-resolved between validation and connection establishment. HTTP connection reuse uses already validated peers.
- Blocked ranges include IPv4 `0.0.0.0/8`, `10.0.0.0/8`, `100.64.0.0/10`, `127.0.0.0/8`, `169.254.0.0/16`, `172.16.0.0/12`, `192.0.0.0/24`, `192.0.2.0/24`, `192.88.99.0/24`, `192.168.0.0/16`, `198.18.0.0/15`, `198.51.100.0/24`, `203.0.113.0/24`, `224.0.0.0/4`, `240.0.0.0/4`; IPv6 `::/96`, `64:ff9b::/96`, `64:ff9b:1::/48`, `100::/64`, `2001::/32`, `2001:10::/28`, `2001:20::/28`, `2001:db8::/32`, `2002::/16`, `3fff::/20`, `fc00::/7`, `fe80::/10`, `fec0::/10`, `ff00::/8`.
- TLS certificate and hostname verification remain on the original URL hostname; the existing test root seam only adds trusted roots. Redirects still use `ValidateSourceURL` for public HTTPS host rules (no credentials, query, fragment, loopback/local host), keep the 5-redirect bound, and every redirected connection re-enters the validating dialer.
- Download request errors are mapped to safe messages; resolver/dial/TLS/URL details and query values are not exposed in returned error text. Existing explicit-only trigger, temporary-file validation/decompression, size limit, atomic publication and previous-file preservation behavior are retained.
- Existing URL restrictions and no-query-expansion behavior are unchanged.

Tests added in `internal/geodata/download_security_test.go` cover: explicit-only publication; gzip download and atomic publication; prior failure preservation cases; wrong-hostname and untrusted TLS; successful local TLS; concurrent request conflict; a table of forbidden destinations and mixed public/non-public answer sets; DNS failure; DNS rebinding (validated literal dialed, no second lookup); redirect rejection and redirect limit; and environment proxy variables ignored by the fixed transport. Tests assert the actual dial destination and that no connection occurs for rejected answer sets.

### 2.2 M-01 exact suffix + GeoSite handling (`internal/profiles/geodata_compile.go`)

- Task 253 rejected every suffix+GeoSite intersection when a category contained any `regex` or `substr` entry, including categories where the specific requested suffix intersection was exactly representable. The corrected logic evaluates exactness per requested rule suffix:
  - A rule suffix `S` is proven fully covered when the category has a `domain` entry whose normalized value is `S` or an ancestor of `S`, or a `substr` entry whose lowercased value is a substring of `S` (including the empty substring, which matches every host in pinned Xray; pinned Xray lowercases both substr values and matched hosts).
  - In either case `S AND (S union other category entries) == S`; any unrelated `regex`/`substr` entries cannot change the intersection for that suffix. The suffix is emitted unchanged without approximation.
  - For suffixes not proven covered, valid `regex` and any `substr` entries still make that specific rule unrepresentable in one flat Xray v26.11.9 rule and are rejected. The diagnostic includes the rule ID, dataset ID and category, the uncovered suffix, and the matcher type. Invalid `regex` entries are ignored as pinned Xray ignores them.
  - Pure `full`/`domain` categories retain the finite full/domain intersection reduction.
- Real pinned `geosite.dat` evidence: 1,584 categories / 374,876 entries; 366,969 `domain`, 7,500 `full`, 397 `regex`, 10 `substr`. Real `substr` entries exist only in `BLOCKED-IN-CN` and `GFWLIST-CN` (`.pimg.tw`, `.sf.net`, `.tuzaijidi.com`, `.wordpress.com`, `2.bahamut.com.tw`). Real `GOOGLE` has 861 `domain`, 125 `full`, and 2 `regex` entries (regex targeting `.googlevideo.com`/`.xn--ngstr-lra8j.com`); suffix `google.com` is now accepted because its domain entry covers the suffix. Real `GFWLIST-CN` suffix `sub.pimg.tw` is accepted because `.pimg.tw` covers it; apex `pimg.tw` remains rejected because the substr entry covers an unbounded set of subdomains but not the apex and cannot be expressed exactly with one flat suffix/full rule.
- **Retained concrete limitation:** for an uncovered suffix, proving a valid `regex` or `substr` entry disjoint would require regex-language/automata analysis; the approved scope forbids adding such a subsystem. Those specific rules remain rejected with diagnostics; no arbitrary exactness is claimed and no approximation or category-wide blanket rejection is used.
- Tests updated in `internal/profiles/profiles_test.go` and `internal/geodata/intersections_download_test.go`, including real-asset GOOGLE covered/uncovered cases, real GFWLIST-CN substr-covered/rejected cases, invalid regex behavior, and diagnostics. `internal/xray/geodata_runtime_test.go` now loads real `GFWLIST-CN` and adds runtime targets proving a GOOGLE covered suffix and `sub.pimg.tw` substr-covered rule block exactly while lookalike boundaries stay direct; the pinned host Xray runtime tests pass.

### 2.3 HAPP pending-update error classification (`internal/api/profiles.go`)

- `happPendingGeoData` now propagates GeoData errors other than `CodeNotFound` instead of converting every lookup error into normal pending/missing state. Genuinely missing pending datasets still return the existing pending response; registry corruption, permission, storage and other operational errors propagate through the existing `vmerrors` conventions.
- `internal/api/task254_test.go` tests both the genuinely missing pending item and a corrupt-registry operational error.

### 2.4 GeoData deletion backup ownership and rollback (`internal/geodata/library.go`)

- Deletion now inspects the target with `Lstat` and refuses a symlink or non-regular target before mutation. It refuses an existing `.deleting` backup of any type (regular file, directory or symlink) before changing anything, preserving it as possible foreign/recovery data; it no longer removes a matching backup path blindly.
- Backup creation uses an atomic no-overwrite hard link (`os.Link`) from the verified target, followed by `Lstat` and `os.SameFile` ownership confirmation. The target inode is removed only after that confirmation.
- If registry publication fails, restoration uses a no-overwrite hard link from the backup to the original path; a foreign path is never replaced. The backup is removed only when it is still the same regular inode; failed restoration or an unexpected backup change preserves recovery information and returns a storage error.
- Added the unexported `Library.saveRegistryHook` test seam for deterministic registry-save rollback testing. `internal/geodata/delete_ownership_test.go` covers existing backup regular/directory/symlink refusal, symlink target refusal, successful deletion, dirty registry-save rollback and restore, and preservation of recovery backup on restore failure.
- Existing Task 252 profile-apply rollback behavior is untouched; `TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply` still passes.

### 2.5 Operator limitation text (`internal/geodata/geodata.go`, `internal/geodata/library.go`)

- View and updater limitation text now explicitly state that expanded exact-intersection rules snapshot category contents at compile time and require profile recompile/re-apply to use category changes made by the native updater.
- No LuCI JavaScript was changed in this task; UI visual behavior was not inspected.

## 3. Verification commands and results

Environment: WSL2 Ubuntu 24.04, Go `go1.27.5 linux/amd64`; test-only pinned host Xray binary `/home/user/work/task253-work/bin/xray-host` (`Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`); real pinned assets under `/home/user/work/task253-work/assets`.

- Baseline recheck: branch `work`, HEAD `0ccca5db931453b637ce14ed0c81c8dd70d9d193`, clean tree, `AGENTS.md` SHA-256 `bb78d3fdc85571146a53a9b90ee8ecc60046c09b88a08bd88f5bbf56da811c36` — **PASS**. `tools/build-test.sh` and `AGENTS.md` unchanged; `main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`.
- `gofmt` on changed Go files — **PASS**.
- `go build ./...` — **PASS**.
- `go vet ./...` — **PASS**.
- `go test -count=1 ./internal/profiles ./internal/geodata ./internal/api` — **PASS** (`FOCUSED_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./internal/xray -run 'TestRealPinnedAssetsAcceptedByHostXray|TestHostXrayExactIntersectionsRuntimeBehavior' -v` — **PASS** (`RUNTIME_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./internal/profiles ./internal/geodata ./internal/happ ./internal/api ./internal/engine ./internal/ubus ./internal/xray` — **PASS** (all packages `ok`).
- `go test -count=1 ./internal/api -run TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply -v` — **PASS** (`ROLLBACK_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./...` — all packages pass except the 3 known environment-dependent unprivileged-WSL `cmd/vpnmand` policy-preflight failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`); `cmd/vpnmand` was not changed and these match the Task 251/252/253 baseline.
- `git diff --check` and staged secret-pattern scan before implementation commit — **PASS**; no credential, private key, subscription URL or secret found in changed files.
- Full Go log: `/home/user/work/task254-work/gotest-all.log` (not part of the repository).

## 4. ARM64 Test Build

- Workflow used unchanged: `tools/build-test.sh` with `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `VERSION=0.2.0-lifecycle`, and `OUT=build/task254-test`.
- Pinned Xray ARM64 input: `/home/user/work/vpn-manager-openwrt/build/task246/root/usr/bin/xray`, 30,015,648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches `tools/xray/manifest.json` target `openwrt-arm64` and ELF `e_machine=b7 00`). The script independently validated the pinned hash and architecture.
- One initial wrapper invocation failed before build because Git-Bash/WSL path handling supplied an invalid Windows-side `XRAY_BIN` path; it exited during input validation before creating or deleting the output directory. The rerun via a WSL script using the explicit WSL path succeeded; no repository script was modified.
- Build result: **PASS**, exit 0. `BUILD` metadata:
  - `BUILD_ID=20261231T090047Z-69d1789`
  - `VERSION=0.2.0-lifecycle`
  - `SOURCE_COMMIT=69d178985f34cf527429782a3ab29676f375acf5`
  - `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-31T09:00:52Z`
- Artifact layout: `/home/user/work/vpn-manager-openwrt/build/task254-test` (ignored build output, 17-file install manifest):
  - `/usr/sbin/vpnmand`: ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; SHA-256 `ed6a58c502d63b39962632588f8ad8cfc238d18f39e6ac39f5142b75a86f46e0`.
  - `/usr/libexec/vpnmanager/vpmtestctl`: ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; SHA-256 `6e1c3393ca01775362a0ceb260ad3cf9988d89832ab5e7033ad6d31cab700335`.
  - `/usr/bin/xray`: pinned ARM64 binary; SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- Build log: `/home/user/work/task254-work/build-arm64.log` (not part of the repository). The Test Build layout was not installed on any router or hardware; no target execution was performed.

## 5. Statuses and remaining limits

- **Implementation:** complete for approved Task 254 scope (SSRF-safe download, rule-specific exact GeoSite coverage with retained concrete rejection, real substr evidence, HAPP pending error propagation, deletion backup ownership/rollback, and operator limitation text).
- **Host-tested:** yes, as listed in §3; no router-side download, network traffic, browser rendering or target ARM64 execution.
- **ARM64 Test Build:** built successfully with unchanged approved workflow; identity recorded in §4.
- **Independent audit:** **NOT PERFORMED** (ready for independent review).
- **Hardware/target test:** **NOT PERFORMED**.
- **Owner acceptance:** **NOT ACCEPTED**; Phase 6 remains **NOT ACCEPTED**.
- **Retained limitation:** uncovered suffix+GeoSite rules with valid regex/substr entries remain rejected specifically because exact disjointness is not established without the forbidden regex/automata analysis; this is reported with rule/dataset/category/suffix/matcher diagnostics and is not claimed as arbitrary exactness.
- **Snapshot limitation:** expanded exact intersections snapshot category contents at compile time; profile recompile/re-apply is required after native updater changes category contents.
- **Push result:** implementation and report/ROADMAP changes are pushed to `origin/work` by normal fast-forward; final remote head is reported in the task completion response.
