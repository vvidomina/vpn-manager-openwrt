# Task 255 — GeoSite Suffix Intersection Semantics and IPv6 Download Address Validation Report

Date: 2026-12-31
Status: **READY FOR INDEPENDENT REVIEW**. Implementation, host tests and ARM64 Test Build are complete for the approved Task 255 scope. Independent audit: **NOT PERFORMED**. Hardware/target test: **NOT PERFORMED**. Owner acceptance: **NOT ACCEPTED**. Phase 6: **NOT ACCEPTED**.

## 1. Baseline and workspace control

- Repository: `vvidomina/vpn-manager-openwrt`; task workspace: `/home/user/work/vpn-manager-openwrt` (WSL2 Ubuntu 24.04). The Windows Freebuff workspace was not used for edits, branch operations, builds or tests.
- Initial observation: the WSL repository was a fresh clone with local `main` at `4ce3471c5468049f7b92ef388629e0520783b4af` and `origin/work` at `fed3aa59b1f0589467b362a348e279bc8f864938`; no local `work` branch existed. Local branch `work` was created as a tracking branch of `origin/work` without modifying files or history. The active baseline before edits was therefore:
  - branch `work`, HEAD `fed3aa59b1f0589467b362a348e279bc8f864938` (`docs: record Task 254 security and exactness corrections`);
  - clean working tree;
  - `main` and `origin/main` `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged);
  - `AGENTS.md` SHA-256 `bb78d3fdc85571146a53a9b90ee8ecc60046c09b88a08bd88f5bbf56da811c36`;
  - `tools/build-test.sh` SHA-256 `2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221` (unchanged).
- `AGENTS.md` was read in full before work, together with the mandatory `openwrt-development-workflow` Skill, `analysis/00-README.md`, the current ROADMAP status, `analysis/14-stage2-decisions.md`, and the Task 253/254 reports and directly relevant code and tests.
- Implementation/test commit: `562490f674b0fc0756339a6e831988ae91b8f9ff` (`fix: correct GeoSite suffix entry analysis and IPv6 download validation`). This report and the documentation/ROADMAP entry are committed separately after the build so the Test Build identity refers to the clean implementation commit.
- No router operation, installation, activation, service restart, UCI/firewall/routing/DNS change, reboot, configuration change or traffic test was performed. No changes were made to `main`, `AGENTS.md` or `tools/build-test.sh`.

## 2. Files changed and reasons

| File | Reason |
| --- | --- |
| `internal/profiles/geodata_compile.go` | M-01: per-suffix/per-entry evaluation, bounded sound disjointness check for end-anchored regex fixed literal tails, coverage and finite intersection handling, specific diagnostics with entry values. |
| `internal/profiles/profiles_test.go` | M-01 regression tests: mandatory unrelated-regex scenario, proven-disjoint/empty, may-intersect, unknown, substr coverage/partial, multiple-suffix outcomes, diagnostics, order/action/ports/default/domainStrategy preservation; existing rejection fixtures updated to potentially intersecting cases. |
| `internal/geodata/download.go` | M-02: add `2001:2::/48` to `blockedDownloadPrefixes`. |
| `internal/geodata/download_security_test.go` | M-02 tests: benchmarking-range classification and representative addresses, dialer refusal before connection, mixed IPv6 answer rejection, globally reachable IPv6 control accepted and dialed. |
| `internal/geodata/intersections_download_test.go` | Real pinned-asset M-01 evidence: unrelated GOOGLE regex entries now give an exact empty intersection/rule elimination; potentially intersecting GOOGLE suffix `com` and real GFWLIST-CN substr apex `pimg.tw` reject with entry diagnostics. |
| `internal/xray/geodata_runtime_test.go` | Host Xray v26.11.9 runtime regression for the synthetic mandatory category and extended real-asset runtime checks. |
| `analysis/14-stage2-decisions.md` | Correct the Task 253 M-01 implementation note with the Task 255 per-entry behavior and M-02 downloader scope; no owner decision changed. |
| `ROADMAP.md` | Append Task 255 implementation/verification status. |
| `analysis/255-geosite-intersection-and-downloader-ipv6-validation-report.md` | This report. |

## 3. M-01 — exact, rule-specific GeoSite suffix intersection

### 3.1 Original over-broad rejection mechanism

Task 254 accepted a suffix only when a category `domain`/`substr` entry fully covered that suffix. For any suffix not proven fully covered, `intersectSuffixesWithGeoSite` rejected the whole rule whenever the category contained any valid `regex` entry or any `substr` entry, regardless of whether that specific entry could affect the requested suffix. Thus a category with `domain:other.example.com` and `regex:^ads[0-9]+\.other\.invalid$` rejected rule suffix `example.com`, even though the regex is unrelated to `example.com`.

### 3.2 Corrected per-suffix, per-entry reasoning

`intersectSuffixesWithGeoSite` now evaluates each normalized rule suffix independently:

1. **Proven fully covered:** if the category contains a `domain` entry equal to the suffix or an ancestor of it, or a `substr` entry whose lowercased value is a substring of the suffix (including the empty substring, which matches every host in pinned Xray), then every host in the suffix set is in the category and the exact result for that suffix is the suffix itself. Other category entries are irrelevant by set semantics: `S AND (S U anything) = S`.
2. **Proven disjoint regex:** otherwise each valid `regex` entry is parsed with Go's standard `regexp/syntax` (`syntax.Perl`, the same Go regexp semantics used by pinned Xray v26.11.9). A bounded sound check accepts disjointness only when the expression is end-anchored with `OpEndText` and has a proven case-sensitive fixed literal suffix `T` (not case-folded, not narrowing through an alternation at the tail). Because `OpEndText` forces every match to end at the end of the input host, every matching host must end with `T`. For suffix `S`: if `len(T) <= len(S)`, `T` must equal the last `len(T)` characters of `S`; if `len(T) > len(S)`, `T` must end with `.`+`S`. A mismatch proves no host in `S` can match, so the entry is ignored for this suffix.
3. **Potentially intersecting / unknown regex:** if the bounded check cannot prove disjointness, the rule is rejected for that specific suffix. A fixed-literal-tail match that is compatible with the suffix is reported as "may intersect"; an expression without a provable end-anchored fixed literal tail (unanchored patterns, top-level alternations without a fixed tail, fold-case literal tails, etc.) is reported as "unknown under bounded analysis". Neither case is guessed to be disjoint or described as mathematically impossible.
4. **Substr entries:** a covering substr is handled by rule 1. Any non-covering substr entry is not proven disjoint, because arbitrary prefix labels below the suffix can still contain the substring; the rule is rejected for that specific suffix as potentially intersecting and not representable exactly.
5. **Finite `full`/`domain` intersections:** after no non-finite entry blocks the suffix, `full` entries inside `S` add exact hosts and `domain` entries inside `S` add their exact category suffix; an empty result drops that suffix's contribution. Results union across rule suffixes; empty-intersection rules are eliminated by the existing compiler path.
6. **Invalid regex:** invalid regex entries are ignored exactly as pinned Xray v26.11.9 logs and ignores them.
7. **Diagnostics:** every rejection names the rule ID, dataset ID and category (existing wrapper), the specific requested suffix, the matcher type and the relevant entry value.

The implementation uses only the Go standard regexp syntax tree and simple literal/suffix comparisons. It does not add a matcher, routing engine, regex engine, automata intersection or custom regex rewriting. Arbitrary regular-language intersection/equivalence is not attempted; unsupported or unknown cases remain specific rule rejections.

### 3.3 Classification summary

| Category | Classification |
| --- | --- |
| `domain` equal to or ancestor of suffix; `substr` value contained in suffix (including empty) | Proven fully covered; suffix emitted unchanged. |
| Anchored regex with fixed literal tail incompatible with suffix | Proven disjoint for that suffix; ignored for that suffix. |
| Regex with fixed tail compatible with suffix | Potentially intersecting / not proven disjoint; rule rejected. |
| Unanchored regex or regex without bounded fixed-tail proof | Unknown under bounded analysis; rule rejected. |
| Substr not contained in suffix | Not proven disjoint (potentially intersecting via prefix labels); rule rejected. |
| `full` inside suffix; `domain` equal/more specific/ancestor cases | Exactly representable finite full/domain contributions (or coverage). |
| Multiple suffixes | Evaluated individually; if any suffix is unrepresentable/unknown, the whole rule is rejected naming that suffix; no suffix is silently dropped. |

### 3.4 Tests and observed results

Unit tests in `internal/profiles/profiles_test.go`:

- `TestCompileWithResolverSuffixPerEntryOutcomes`:
  - Mandatory category `domain:other.example.com` + `regex:^ads[0-9]+\.other\.invalid$`, rule suffix `example.com`, ports 443–443, action BLOCK: accepted; compiled rule has exactly `DomainSuffixes: ["other.example.com"]`, no `GeoSite`, no `ExactDomains`, ports preserved, surrounding rule order and `DefaultAction=direct`, `DomainStrategy=IPIfNonMatch` preserved.
  - Same category with suffix `unrelated.test`: proven-disjoint regex plus no matching full/domain entry gives an exact empty intersection; rule eliminated while later rule stays.
  - Multiple suffixes `example.com` + `example.org`: result `other.example.com`; the second suffix contributes empty.
  - Multiple suffixes covered+finite: suffix `example.com` covered by domain, suffix `other.org` yields `exact.other.org` and `sub.other.org`; both retained.
  - Potentially intersecting regex (`^ads[0-9]+\.example\.com$`), unknown regex (`(.*)blogspot\.(.*)`), and non-covering substr (`tracker`) reject with `VM_ERR_VALIDATION`; each diagnostic contains rule ID, `system_geosite:<category>`, suffix, matcher type, and quoted entry value.
  - Multiple suffixes `example.com` + `unrelated.test` with regex `^ads[0-9]+\.unrelated\.test$`: whole rule rejected naming `unrelated.test` and the regex entry; `example.com` is not used to silently drop the unrepresentable suffix.
- `TestCompileWithResolverRuleSpecificGeoSiteCoverage` retains covered-domain and covered-substr acceptance, invalid-regex ignore/empty elimination, and now tests rejection with entry evidence for regex `other.invalid` and substr apex `cdn.example`.
- `TestCompileWithResolverExactIntersections` retains pure `full`/`domain` intersections, empty elimination, exact-domain+GeoSite behavior and IPv4/CIDR+GeoIP behavior; its `regex-only` fixture now uses a potentially intersecting regex for suffix `unrelated.test` and checks suffix/matcher diagnostics.

Real pinned-asset tests in `internal/geodata/intersections_download_test.go` (pinned release `20261230232635`, commit `0f8082e3b11bbe8ee65f26de86cbd2e0d510c983`):

- Real `GOOGLE` regex entries are end-anchored with fixed tails `.googlevideo.com` and `.xn--ngstr-lra8j.com`. Suffix `unrelated.test` is proven disjoint and has no matching full/domain entry, so compilation succeeds with an empty intersection and the rule is eliminated.
- Real `GOOGLE` suffix `com` is compatible with the regex fixed tail `.googlevideo.com`; compilation rejects the specific rule with `google-intersecting`, `system_geosite:GOOGLE`, `com`, `regex` and `googlevideo` evidence.
- Real `GFWLIST-CN` suffix `sub.pimg.tw` remains accepted by the covering substr `.pimg.tw` and covered domain `google.com`; apex `pimg.tw` remains rejected with `substr-apex`, `system_geosite:GFWLIST-CN`, `substr`, `.pimg.tw` and `pimg.tw` evidence (the category also has unknown unanchored regex entries, but the substr entry is reported first in entry order).

Host runtime test (`internal/xray/geodata_runtime_test.go`, `TestHostXrayExactIntersectionsRuntimeBehavior`) uses a temporary synthetic GeoSite dataset imported through the library with category `M01` containing `domain:other.example.com` and `regex:^ads[0-9]+\.other\.invalid$`, mapped to the generated `ext:` rule. The pinned host Xray v26.11.9 binary accepted the generated configuration (`Configuration OK.`). Observed proxy-runtime results on the backend port:

- `other.example.com` — blocked; `sub.other.example.com` — blocked (exact category suffix, later direct rule does not override first-match order).
- `example.com` — direct; `sub.example.com` — direct; `notother.example.com` — direct (no broadening to the rule suffix or lookalikes).
- `ads1.other.invalid` — direct (regex matches the hostname, but the host is outside the rule suffix; the regex is not smuggled into the emitted rule).
- `other.example.com` on the mismatched port — direct (rule port condition preserved).

Existing real-asset runtime targets remain observed: `google.com`/`sub.google.com` blocked, `notgoogle.com` direct; `sub.pimg.tw`/`x.sub.pimg.tw` blocked, `other.pimg.tw`/`pimg.tw` direct.

## 4. M-02 — IPv6 downloader destination validation

- Exact correction: `internal/geodata/download.go` adds `netip.MustParsePrefix("2001:2::/48")` to `blockedDownloadPrefixes`. Only this task-identified missing non-globally-reachable range was added; no general IPv6 routing or interception feature was introduced.
- `isPublicDownloadAddr` rejects addresses in `2001:2::/48` while preserving all existing IPv4/IPv6 special-purpose checks. A globally reachable IPv6 address is not rejected merely because it is IPv6: `2606:4700:4700::1111` and `2001:4860:4860::8888` classify as public; `2001:2:1::1` (outside the `/48`) classifies as public; representative in-range addresses `2001:2::1`, `2001:2:0:1::1`, `2001:2:0:ffff:ffff:ffff:ffff:ffff` classify as forbidden.
- Focused tests in `internal/geodata/download_security_test.go`:
  - `TestDownloadRejectsNonPublicDestinations` now includes the three representative `2001:2::/48` cases and mixed public IPv6 + benchmarking answers in both orders. Each fails with `CodeValidation` "public internet address", performs zero dials, preserves the previous valid dataset and leaves no temporary file.
  - `TestDownloadIPv6BenchmarkingAndPublicIPv6Classification` checks the classifier table and runs a real local-TLS download whose DNS answer is public IPv6 `2606:4700:4700::1111`; the download succeeds, published bytes match, and the captured dial destination is exactly `[2606:4700:4700::1111]:443`.
- Existing SSRF tests in that file continued to pass unchanged: explicit-only trigger and atomic publication, gzip decompression, failure preservation, TLS hostname/certificate verification, concurrent-download conflict, DNS failure, validated-literal dial with no rebinding, redirect rejection and limit, and proxy environment variables ignored. The existing production design (resolve immediately before each new connection, reject whole mixed answer set, dial validated IP literal, verify TLS against the original hostname, validate every redirect) is unchanged.

## 5. Commands run and actual results

Environment: WSL2 Ubuntu 24.04; Go `go1.27.5 linux/amd64`; test-only pinned host Xray `/home/user/work/task253-work/bin/xray-host` (`Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`, SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`); real pinned assets under `/home/user/work/task253-work/assets` (`geosite.dat` SHA-256 `e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46`, `geoip.dat` SHA-256 `f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3`).

- Baseline recheck and local `work` tracking branch creation from `origin/work` — **PASS**. `AGENTS.md` and `tools/build-test.sh` hashes matched the baseline; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`.
- `gofmt` on all changed Go files — **PASS**.
- `git diff --check` — **PASS** (no whitespace errors; no secrets in the source/test diff).
- `go test -count=1 ./internal/profiles ./internal/geodata ./internal/api` — **PASS** (`FOCUSED_OK`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./internal/xray -run 'TestRealPinnedAssetsAcceptedByHostXray|TestHostXrayExactIntersectionsRuntimeBehavior' -v` — **PASS** (both tests `PASS`, including synthetic M-01 runtime targets and `Configuration OK.`).
- `go vet ./...` — **PASS** (`VET_EXIT=0`).
- `go build ./...` — **PASS** (`BUILD_EXIT=0`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./internal/profiles ./internal/geodata ./internal/xray ./internal/api` — **PASS** (all four packages `ok`).
- `go test -count=1 ./internal/api -run TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply -v` — **PASS** (`ROLLBACK_EXIT=0`).
- `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host go test -count=1 ./...` — all packages pass except the 3 known environment-dependent unprivileged-WSL `cmd/vpnmand` policy-preflight failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`). These match the Task 251–254 baseline and are not relabeled as passing; `cmd/vpnmand` was not changed. Full log: `/home/user/work/task255-work/gotest-all.log` (not part of the repository).
- Implementation commit `562490f674b0fc0756339a6e831988ae91b8f9ff` pushed as normal fast-forward to `origin/work`; `origin/main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`.

## 6. ARM64 Test Build

- Workflow used unchanged: `tools/build-test.sh` (SHA-256 `2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221`), with `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `VERSION=0.2.0-lifecycle`, `OUT=build/task255-test`, and pinned ARM64 Xray input `/home/user/t220-sdk-backup/root/usr/bin/xray` (30,015,648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; the build script independently validated source hash and ELF machine). The original WSL `build/task246` copy was absent after the workspace re-clone; the identical pinned hash-matched input was reused from existing backups. No repository build script was modified.
- Build result: **PASS**, exit 0. `build/task255-test/BUILD`:
  - `BUILD_ID=20261231T094725Z-562490f`
  - `VERSION=0.2.0-lifecycle`
  - `SOURCE_COMMIT=562490f674b0fc0756339a6e831988ae91b8f9ff`
  - `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-31T09:47:29Z`
- Artifact layout: `/home/user/work/vpn-manager-openwrt/build/task255-test` (ignored build output, 17-file install manifest):
  - `/usr/sbin/vpnmand`: ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; SHA-256 `ef1cddfcab5c4369ded5ecf96d48d638da7f9c6afc61893666429784af130d46`.
  - `/usr/libexec/vpnmanager/vpmtestctl`: ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; SHA-256 `f91abbe70f80c7fce2482b9140ccd1020a994ce9c2001cf7cc5b605eae62acc3`.
  - `/usr/bin/xray`: pinned ARM64 binary; SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- Build log: `/home/user/work/task255-work/build-arm64.log` (not part of the repository). The Test Build layout was not installed on any router or hardware; no target execution was performed.

## 7. Skipped checks and why

- LuCI Node/UI checks and browser exercise were not run because no LuCI JavaScript, API contract, profile UI or packaging UI file was changed by this task.
- Router installation, activation, hardware execution and traffic tests were not performed because Task 255 explicitly excludes them.
- Independent audit was not performed by this task.
- Full `go test ./...` was run; the only failures were the 3 known unprivileged-WSL environment-dependent `cmd/vpnmand` policy-preflight tests listed in §5.

## 8. Remaining limitations and risks

- The regex disjointness analysis is deliberately bounded: it proves disjointness only for end-anchored expressions with a case-sensitive fixed literal tail. Unanchored regexes, top-level alternations without a provable fixed tail, case-folded literal tails and other complex expressions are classified as unknown, and fixed-tail-compatible regexes are classified as potentially intersecting. Such specific rules are rejected with rule/dataset/category/suffix/matcher/entry diagnostics rather than approximated; no arbitrary regex intersection or equivalence is claimed.
- Non-covering substr entries remain rule-specific rejections because arbitrary prefix labels can match the substring; no claim of disjointness is made without proof.
- A rule with multiple domain suffixes is rejected as a whole when any one suffix has a potentially intersecting or unknown matcher, so no suffix is silently dropped. This is intentional exactness behavior.
- Real pinned `geosite.dat` categories with unanchored regex entries (for example `GFWLIST-CN`) still reject uncovered suffixes that are not covered by a domain/substr entry; covered suffixes such as `sub.pimg.tw` and `google.com` remain accepted.
- Expanded exact-intersection rules still snapshot category contents at profile compile time; native updater changes require profile recompile/re-apply as already documented in Task 254.
- M-02 concerns downloader destination-address validation only. IPv6 routing/interception remains out of scope.

## 9. Router and traffic confirmation

No router operation, installation, removal, activation, service restart, reboot, UCI/firewall/routing/DNS/conntrack change, configuration change, traffic test or hardware test was performed. The Test Build artifact was not installed on any device.

## 10. Statuses

- **Implemented:** yes, for the approved Task 255 M-01 and M-02 scope.
- **Host-tested:** yes, as listed in §5 (unit tests, real pinned-asset tests, pinned host Xray v26.11.9 runtime tests, `go vet`, `go build`, rollback test, full suite with the 3 known environment-dependent failures).
- **Built (ARM64 Test Build):** yes, unchanged `tools/build-test.sh`, build `20261231T094725Z-562490f`, identity and hashes in §6.
- **Independently audited:** **NOT PERFORMED** (ready for independent review only).
- **Hardware-tested / target-verified:** **NOT PERFORMED**.
- **Owner-accepted:** **NOT ACCEPTED**.
- **Phase 6:** **NOT ACCEPTED**.

READY FOR INDEPENDENT REVIEW
