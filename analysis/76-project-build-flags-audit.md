# Task 76 — Project Build Flags Audit and Build Contract

Status: audit complete (2026-12-01). The owner's decisions O-1, O-2, O-4, O-5 and O-6 were applied on 2026-12-02; O-3 is deferred. Implementation record and final measurements: §13.
Date: 2026-12-01 (audit), 2026-12-02 (decisions applied).

> **Current-state note (Task 77, 2026-12-02).** This report owns the `vpnmand`
> build contract. Sections 1–12 describe the audit-time state and are historical
> evidence; §13 is the accepted contract in force. `go 1.27.4` is the minimum
> required toolchain, not a prohibition on newer toolchains. The host contract
> (`CGO_ENABLED=0`, `-ldflags "-s -w"`, no `-trimpath`/`-buildvcs=false`) and
> the cross contract (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0`,
> `-trimpath -buildvcs=false`, `-ldflags "-s -w"`) are separate and must not be
> conflated. Xray build configuration is out of scope and unchanged.
Base: `main` @ `3576bfa42fe3c252293f0a94d21ac874ef0fea17` (`merge: integrate task 75 Storage and procd R3`).
Branch: `task-76-build-flags-audit`.

Xray build configuration is **out of scope**. No Xray command, flag, version, source or document was touched; see §10.

---

## 1. Executive summary

1. The project has exactly **one** project-owned build entry point that contains flags: the root `Makefile`. There is no OpenWrt package `Makefile`, no CI workflow, no build shell script, and no `go generate`/tooling configuration in the repository.
2. At audit time only the `cross` target carried flags. The `build` (host) target and the `all` aggregate carried none, so the host binary inherited the build environment — including `CGO_ENABLED`, which on a normal Linux host defaults to `1`. This was measured: `make build` on Linux produced a **dynamically linked** binary (`CGO_ENABLED=1`, `libc.so.6`), while the same source cross-built for arm64 is statically linked. Since O-1/O-2 the host target pins `CGO_ENABLED=0` and both targets apply `-s -w` (§13.1).
3. `GOARM64=v8.0` is functionally **redundant**: Go documents `v8.0` as the default for `GOARCH=arm64`, and the audited build with `GOARM64` unset produced a **byte-identical** arm64 binary with the same build ID. It is harmless and self-documenting, and should be kept.
4. `-trimpath` and `-buildvcs=false` are both **effective** and are the two settings that currently make the cross-build reproducible: two independent arm64 builds (Windows host toolchain and WSL Linux host toolchain, same Go 1.27.4) produced the same Go build ID, and no host filesystem path remains in the binary.
5. The `CGO_ENABLED` discrepancy is resolved: `CGO_ENABLED=0` is the binding contract for `vpnmand` (`Makefile` `cross`, `AGENTS.md` §5, `analysis/52` §11.2). The `CGO_ENABLED=1` sentence in `analysis/52` §11.3 described the generic OpenWrt feed Go build mechanism and the abandoned cgo/`libubus` transport (variant A, superseded in task 66); it was **stale for `vpnmand`** and has been corrected. It remains true for the feed mechanism itself: an OpenWrt package that does not override the variable builds with `CGO_ENABLED=1`, so a future package recipe must set it to `0` explicitly.
6. `analysis/52` §11.3 also claimed version injection through `-X main.Version=...`. `main.Version` is a `const`, and the linker **silently ignores** `-X` for a constant: `go build -ldflags "-X main.Version=9.9.9"` succeeded, and the binary still printed `vpnmand 0.2.0-r3`. That statement was corrected to describe the actual state.
7. At audit time there was no stripping, no custom build ID, no linker flags, no version injection, no `-tags` and no `-gcflags` for `vpnmand`; each changes binary size, debuggability or release metadata, so none was added without a decision. The owner has since accepted O-1 (`CGO_ENABLED=0` on the host target), O-2 (`-ldflags "-s -w"` on every `vpnmand` build) and O-4 (keep the default Go build ID), and O-5/O-6 were applied to `fmt-check` and `go.mod`; O-3 remains deferred. See §13.
8. The default aggregate target `make all` runs `fmt-check` with `gofmt -l .`. On a Windows worktree with `core.autocrlf=true` it fails for every CRLF file (19 files, all in `internal/ubus`), even though the committed blobs are LF and the same check passes on Linux. This is a host-tooling defect of the check, not a formatting defect of the sources.

Recommended `vpnmand` build contract (details in §7): keep the `cross` recipe as the authoritative target build; treat `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 -trimpath -buildvcs=false` as required, and everything else as optional/not yet decided. The owner subsequently accepted O-1, O-2 and O-4 and applied O-5/O-6, so the contract in force is: `CGO_ENABLED=0` on host and cross, `-trimpath -buildvcs=false` on cross, `-ldflags "-s -w"` on both, the default Go build ID, and `go 1.27.4` in `go.mod` (§13).

---

## 2. Inventory of inspected build entry points

| Entry point | Exists | Contains flags | Notes |
|---|---|---|---|
| `Makefile` (root) | yes | yes (`cross` only) | Targets: `all`, `build`, `test`, `vet`, `fmt`, `fmt-check`, `cross`, `clean` |
| `go.mod` | yes | n/a | `module github.com/vvidomina/vpn-manager-openwrt`, `go 1.27.4` (was `go 1.22` at audit time, raised under O-6), no `toolchain` line (deliberate, §13.3), no dependencies |
| OpenWrt package recipe (`package/`, APK/IPK `Makefile`) | **no** | — | Confirmed by repository tree; only `files/init.d/vpnmanager` and `files/usr/share/vpnmanager/defaults/settings.json` exist under `files/` |
| CI workflows (`.github/workflows`, other CI) | **no** | — | `.github` does not exist |
| Build shell scripts | **no** | — | `stage1/collect.sh` is a read-only device survey over SSH, not a build script |
| `go generate` / tool directives | **no** | — | No `//go:generate` in the tree |
| `files/init.d/vpnmanager` | yes | n/a | Runtime/procd script; installs nothing, builds nothing |
| Documentation with build descriptions | yes | n/a | `AGENTS.md` §5; `analysis/52-runtime-integration-plan.md` §11.1–§11.4; older reports 48–50, 61, 67–69, 75 |

`make` is not installed in the Git Bash environment on the Windows working machine, so `Makefile` targets were executed in WSL2 Ubuntu 24.04, where `make` and `gcc` are present (`make` 4.x, `/usr/bin/gcc`). The Windows toolchain (`go1.27.4 windows/amd64`) was used for the direct `go build` comparisons.

---

## 3. Existing flags and their actual effects

### 3.1 `Makefile` contents (audit-time snapshot)

```make
GO ?= go
BIN ?= vpnmand
OUTDIR ?= build
OUT ?= $(OUTDIR)/$(BIN)
PKG ?= ./cmd/vpnmand
GOARM64 ?= v8.0

build:
	@mkdir -p $(OUTDIR)
	$(GO) build -o $(OUT) $(PKG)

cross:
	@mkdir -p $(OUTDIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=$(GOARM64) \
		$(GO) build -trimpath -buildvcs=false -o $(OUTDIR)/$(BIN)-linux-arm64 $(PKG)
```

The recipes in force after the owner's decisions (O-1, O-2, O-5) are listed in §13.1 and §13.2.

### 3.2 Flag-by-flag classification

| Setting | Where set | Build path | Effective? | Classification |
|---|---|---|---|---|
| `CGO_ENABLED=0` | `Makefile` `cross`; `AGENTS.md` §5; `analysis/52` §11.2 | cross only | yes — `go version -m` reports `CGO_ENABLED=0`, result is statically linked | **Required** for target builds (project contract, no `import "C"` anywhere) |
| `CGO_ENABLED` (host) | `Makefile` `build` (`CGO_ENABLED=0`, added under O-1) | `build`, `all` | yes — build info reports `CGO_ENABLED=0`; the Linux host binary is `statically linked` and `ldd` reports `not a dynamic executable` | **Required** by owner decision O-1 (§13.1); before O-1 it was inherited from the environment |
| `GOOS=linux` | `Makefile` `cross` | cross | yes | **Required** |
| `GOARCH=arm64` | `Makefile` `cross` | cross | yes | **Required** (Go name for OpenWrt `aarch64_cortex-a53`) |
| `GOARM64=v8.0` | `Makefile` `cross` (variable `GOARM64 ?= v8.0`) | cross | yes, but equals the Go default: `go help environment` — "Valid values are v8.0 (default)…"; unset build was byte-identical | **Redundant but kept** (explicit intent, costs nothing) |
| `-trimpath` | `Makefile` `cross` | cross | yes — `-trimpath=true` in build info; host path occurrences 0 vs 1 without it | **Required** for reproducibility |
| `-buildvcs=false` | `Makefile` `cross` | cross | yes — no `vcs=git` / `vcs.revision` / `vcs.time` / `vcs.modified` in build info; module line becomes `(devel)` instead of a `v0.0.0-<timestamp>-<sha>` pseudo-version | **Required** for reproducibility (and it keeps the build independent of `.git` presence) |
| linker flags `-ldflags` | `Makefile` `build` and `cross` (`STRIP_FLAGS ?= -s -w`, added under O-2) | host and cross | yes — both artifacts are `stripped` with `nm` reporting no symbols; the host build info additionally records `-ldflags="-s -w"` | **Required** by owner decision O-2 (§13.1) |
| `-s -w` (strip symbols/DWARF) | `Makefile` `build` and `cross` via `STRIP_FLAGS` | host and cross | yes — `file` reports `stripped` and `go tool nm` reports `no symbol section` / `no symbols`; no DWARF remains | **Required** by owner decision O-2 (§13.1, §13.4) |
| build ID (`-buildid=`) | nowhere for `vpnmand` | — | default content-derived Go build ID is present (`go tool buildid`, ELF `BuildID[sha1]`) | **Absent**; good as is |
| version injection `-X` | `analysis/52` §11.3 claimed it; `Makefile` never passed it | — | `main.Version` is a `const`; `-X main.Version=9.9.9` was **silently ignored** (binary printed `0.2.0-r3`) | **Claim corrected**; no code change (§9) |
| `-tags`, `-gcflags`, `-asmflags`, `-mod`, `GOFLAGS`, `GOEXPERIMENT` | nowhere | — | n/a | **Absent**; nothing proposes them |
| `GOTOOLCHAIN=auto` | environment (WSL/WSL Go install), not the repo | all | yes | **Environment**, not a project flag; the toolchain floor now comes from `go.mod` (`go 1.27.4`, O-6) |

### 3.3 Observable metadata of the audited cross binary

`go version -m build/vpnmand-linux-arm64` after `make cross`:

```
dep	github.com/vvidomina/vpn-manager-openwrt	(devel)
build	-buildmode=exe
build	-trimpath=true
build	CGO_ENABLED=0
build	GOARCH=arm64
build	GOOS=linux
build	GOARM64=v8.0
```

`file`: `ELF 64-bit LSB executable, ARM aarch64, statically linked … with debug_info, not stripped`.
No `vcs` keys, no absolute host paths.

---

## 4. Host versus cross-build comparison

| Property | `make build` (host) | `make cross` (target) |
|---|---|---|
| OS / arch | host (`windows/amd64` here, `linux/amd64` in WSL) | `linux/arm64` |
| `CGO_ENABLED` | inherited: `0` on this Windows box, `1` in WSL | `0`, pinned by the recipe |
| Linkage (Linux host) | **dynamic**, `libc.so.6`, `interpreter /lib64/ld-linux-x86-64.so.2` | **static** |
| `-trimpath` | no | yes |
| `-buildvcs=false` | no — `vcs.revision=3576bfa…`, `vcs.time`, `vcs.modified=false` stamped | yes — no VCS stamping |
| Build ID | content-derived | content-derived, reproducible across hosts |
| Size (measured) | 5 303 209 B (WSL `linux/amd64`, cgo=1); 5 353 984 B (Windows `windows/amd64`) | 5 029 219 B (`linux/arm64`, identical in WSL and Windows) |
| Reproducible | not evaluated as a contract; embeds VCS + host paths | yes within one Go toolchain version (identical Go build ID from two hosts) |

The host target is a developer convenience: it must build and run on the developer machine, including Windows. It therefore legitimately does not pin a target triple. Its only unintended property is that it does not pin `CGO_ENABLED` either, so the same `make build` yields a glibc-dependent binary on Linux and a static one on Windows. This does not affect the shipped artifact, because packaging uses a cross/package build, not `make build`.

The future OpenWrt package build is a **third** path: it is driven by the SDK's `golang-package.mk`, runs inside the SDK with its own `GOOS`/`GOARCH`/`CC`, and can override `CGO_ENABLED`. It cannot be exercised here (no SDK in the environment) — see §9.

---

## 5. The `CGO_ENABLED` discrepancy and its resolution

Statements found before this audit. Quotations of the then-current Russian
documents are given as translated excerpts, not as verbatim quotations:

| Location | Statement | Status |
|---|---|---|
| `Makefile` `cross` | `CGO_ENABLED=0` | Implementation — authoritative |
| `AGENTS.md` §5 | Translated excerpt: "`CGO_ENABLED=0` is the active build contract, confirmed by the `Makefile`" | Agrees with implementation |
| `analysis/52` §11.2 | Translated excerpt: "The active build contract is `CGO_ENABLED=0` … cgo, `CC`/`CXX` and `CGO_*` are not required" | Agrees |
| `analysis/52` §11.3 item 3 | Translated excerpt: "Flags: `-trimpath`, `-buildvcs=false`, `-ldflags "-s -w"` (as in the feed), `CGO_ENABLED=1`" | **Stale** — corrected |
| `analysis/52` appendix A / §11.6 table | feed `golang-package.mk`: `CGO_ENABLED=1`, `-linkmode external` | True statement about the **feed mechanism**, not about `vpnmand` |

Resolution:

1. `CGO_ENABLED=0` is correct and binding for `vpnmand`. The source tree contains no `import "C"` and `go.mod` has no dependencies, so cgo can only add a libc dependency; the ubus transport is pure Go (variant D, decision in task 66), so `libubus`/`libubox` ABI is not used.
2. The §11.3 sentence conflated three different things: the generic OpenWrt feed Go mechanism (which does default to `CGO_ENABLED=1` and `-linkmode external`), the abandoned cgo transport variant A, and this project's actual build. `analysis/52` §11.3 describes **our** package build scheme, so the correct value there is `0`.
3. `-ldflags "-s -w"` was described "as in feed". It is not applied by any project build today; it has been demoted to an optional, decision-requiring optimization rather than stated as part of the scheme.
4. Correction applied: `analysis/52-runtime-integration-plan.md` §11.3 items 3 and 4 only. Values elsewhere in the plan already said `CGO_ENABLED=0` and were left untouched, as were §11.3.1 (Xray) and §11.2.
5. Consequence for the future package recipe: an OpenWrt recipe must set `CGO_ENABLED:=0` explicitly (for example through `GO_PKG_BUILD_VARS`), because the feed default is `1`. This is recorded as an unverified requirement in §9, not as a fact.

---

## 6. Documentation agreement check

| Document | Claim | Agrees with implementation? |
|---|---|---|
| `AGENTS.md` §5 | `CGO_ENABLED=0` contract; no cgo/`libubus`; no package Makefile yet | yes (not edited — reserved for the next task) |
| `analysis/52` §11.1–§11.2 | target `aarch64_cortex-a53`, SDK, `CGO_ENABLED=0`, reproduciblity outside SDK limited by Go version | yes |
| `analysis/52` §11.3 items 3–4 | `CGO_ENABLED=1`, `-X main.Version` injection | **no** — corrected |
| `analysis/52` §11.3.1 (Xray) | `CGO_ENABLED=0 … -ldflags "-s -w"` for Xray | out of scope; **not edited** |
| `analysis/73` Xray comparison | `-gcflags`, `-X core.build`, `-s -w -buildid=` for Xray | out of scope; **not edited** (correctly Xray-specific, must not be copied to `vpnmand`) |
| `analysis/00-README.md` line 12 | `CGO_ENABLED=0` static builds; `-race` unavailable without cgo/gcc | yes |
| Reports 48/49/50/61/67/68/69/75 | cross commands with `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 … -trimpath -buildvcs=false` | yes — match the current recipe |
| `analysis/02` line 385 | suggests `-ldflags="-s -w"` for the daemon due to flash constraints | an unadopted suggestion, not a statement of fact; see §8 |
| `analysis/44` §232, §274 | Translated excerpt: "`gofmt -l` is empty" | true on Linux/LF checkout; on a Windows/CRLF worktree the old `gofmt -l` check reported 19 phantom files (§8.1) — fixed under O-5 (§13.2) |
| `analysis/52` §2.1 | `go 1.22` in the module table | corrected to `go 1.27.4` (O-6) |

---

## 7. Recommended `vpnmand` build contract

### 7.1 Keep unchanged (binding)

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -trimpath -buildvcs=false -ldflags "-s -w" \
  -o build/vpnmand-linux-arm64 ./cmd/vpnmand
```

* `CGO_ENABLED=0` — required: pure-Go project, static target binary, no SDK C toolchain needed for compilation.
* `GOOS=linux`, `GOARCH=arm64` — required target.
* `GOARM64=v8.0` — keep as documentation of the target CPU baseline; measured as identical to the default, so it cannot regress anything.
* `-trimpath`, `-buildvcs=false` — required for reproducibility and for keeping host paths and repository state out of the artifact.
* `-ldflags "-s -w"` — required by owner decision O-2 for every `vpnmand` build, host and cross. The same flags are applied to the host `build` target together with `CGO_ENABLED=0`.
* No `-buildid=` — owner decision O-4 keeps the default content-derived Go build ID.
* `main.Version` remains a `const`; version handling is a separate task (O-3, deferred).

### 7.2 Recommendations requiring the owner's decision

| # | Proposal | Why it needs a decision | Effect if adopted |
|---|---|---|---|
| O-1 | Pin `CGO_ENABLED=0` in the host `build` target (or add a separate `build-host` target) | Changes the developer host binary: removes the cgo resolver/`os/user` paths, makes the Linux host binary static and closer to the shipped artifact | observable difference in host binary linkage; no effect on the shipped artifact |
| O-2 | Apply `-ldflags "-s -w"` to every `vpnmand` build | `-s -w` removes the ELF symbol table and DWARF debug information. This makes DWARF-dependent source-level debugging and external symbolization harder, but preserves Go runtime metadata used for function names and file/line information in built-in stack traces. Smaller artifact, `go tool nm`/`objdump` symbol-level inspection degrades | accepted: applied to host and cross; measured host 5 353 984 B → 3 636 736 B, cross 5 029 219 B → 3 408 032 B (§13.4) |
| O-3 | Inject the version through `-X` | Requires converting `main.Version` from `const` to `var`, plus a release-metadata policy (tag/SHA/date). `-X` on the current const is silently ignored, so a release built with such a flag would ship a wrong version string | release metadata and `-version` output semantics change |
| O-4 | Set `-buildid=` (empty) as Xray's upstream README does | Suppresses Go's content-derived build ID, which is the only currently reliable link between an artifact and its inputs; it is Xray-specific practice and must not be carried over without a reason | loses build-ID provenance |
| O-5 | Make `fmt-check` line-ending independent (`.gitattributes` with `eol=lf`, or `gofmt` over LF-normalized content) | Changes checkout behavior for every developer and CI | `make all` would pass on Windows; repository-wide newline policy change |
| O-6 | Raise `go.mod` to the actual toolchain (`go 1.27` or a `toolchain` directive) | Changes the language/stdlib version floor and the minimum accepted toolchain for anyone building the project | accepted: `go.mod` now requires `go 1.27.4`, no `toolchain` directive needed (§13.3) |

Dispositions (2026-12-02): **O-1 accepted and implemented**; **O-2 accepted and applied** to host and cross; **O-3 deferred**, not implemented; **O-4 decided** — default Go build ID kept, no `-buildid=`; **O-5 accepted and implemented**; **O-6 accepted and implemented**. Details and final measurements are in §13.

### 7.3 Findings reported but not changed (out of audit scope)

* `analysis/52` §11.3 item 2 still lists `DEPENDS:=+libubus +libubox +libblobmsg-json`, which contradicts §11.2 (translated excerpt: "the `libubus`/`libubox` ABI is not used"). This is a package-dependency statement, not a build flag; it needs an owner/architecture decision and was left untouched.
* The stale `schema.json`/data-file gap and other R3 items are unrelated to this audit.

---

## 8. Host-tooling defect observed

### 8.1 `make all` / `fmt-check` and CRLF

`fmt-check` runs `gofmt -l .` and fails on any output. On this Windows worktree (`core.autocrlf=true`, no `.gitattributes`) the committed blobs are LF but the worktree files are CRLF, so `gofmt` reports every CRLF file as needing formatting:

```
$ gofmt -l .          # Windows worktree
internal\ubus\auth.go
internal\ubus\auth_test.go
… (19 files, all under internal/ubus)
```

`gofmt -d internal/ubus/auth.go` shows a whole-file diff in which every changed line differs only by the trailing `^M`. On Linux (LF worktree, from the same commit) the identical check lists nothing and `make all` exits 0. So the sources are formatted; the check is line-ending sensitive. This is a real defect of the default aggregate target in the Windows development environment; it was reported here at audit time and has since been fixed under O-5 (§13.2).

### 8.2 `make` availability

GNU `make` is absent in Git Bash on the Windows machine (`make: command not found`), so history shows recipes being replayed by hand (reports 50, 69). `make` exists in WSL Ubuntu 24.04, where both targets were executed for this audit; both succeeded.

---

## 9. Unverified OpenWrt production-build assumptions

None of the following was verified — no OpenWrt SDK, target rootfs, container or device window was used in this task:

1. That an OpenWrt package recipe for `vpnmand` can build with `CGO_ENABLED=0` under `golang-package.mk` without setting `-linkmode external` and without touching `CC`. The SDK mechanism is expected to need an explicit override, but this was **not** tested.
2. That `-trimpath -buildvcs=false` behave identically when Go runs under the SDK's environment (SDK `go` may differ from 1.27.4) and when the package is built from a tarball outside a Git checkout. `-buildvcs=false` removes `.git` dependence, which is the main expected benefit, but this is reasoning, not measurement.
3. That the resulting arm64 binary runs on `aarch64_cortex-a53` under OpenWrt 25.12.6 (musl): no target execution was performed in this task. Earlier device validation (report 69) used a `-trimpath -buildvcs=false` build of the same recipe, so the flag set itself is not novel, but this audit did not run on the device.
4. That package metadata (`apk`, `-ldflags` if adopted, version strings) is unaffected by the audited flags. Not reproducible without the SDK.
5. APK size/RSS targets (Q-6, RB-13) with and without O-2 stripping — not measured.
6. Reproducibility across **different** Go toolchain versions — only same-version (1.27.4) reproducibility across two hosts was measured.

A host build and an out-of-SDK cross-build do **not** prove SDK/package behavior, and are not reported as if they did.

---

## 10. Xray exclusion — confirmation

* No Xray build command, flag, source version, commit, variant or registry was inspected for change, edited, or recommended to change.
* `analysis/73-xray-build-comparison.md` was read only to confirm that its flags (`-gcflags="all=-l=4"`, `-X core.build`, `-s -w -buildid=`) are Xray-specific and must not be transferred to `vpnmand`. It was **not edited** (byte-for-byte unchanged).
* `analysis/52` §11.3.1 (own Xray build, D-15 full build) and §11.6 were **not edited**; only §11.3 items 3–4, which describe `vpnmand`, changed.
* No shared build logic was refactored; the `Makefile` contains no Xray rules at all, and the `Makefile` was not modified.
* Full-versus-Minimal (D-15) was not reopened.

---

## 11. Commands executed and results

Environment: Windows 11 host, `go1.27.4 windows/amd64` (Git Bash); WSL2 Ubuntu 24.04, `go1.27.4 linux/amd64`, `gcc` present, GNU `make` present. Branch `task-76-build-flags-audit` at base `3576bfa…`. This table records the audit before the owner's decisions; the post-decision run is in §13.5.

| # | Command | Result |
|---|---|---|
| 1 | `go build -o /tmp/t76/host-noflags.exe ./cmd/vpnmand` | exit 0; 5 353 984 B; build info: `CGO_ENABLED=0`, `GOOS=windows`, `GOARCH=amd64`, `vcs.revision=3576bfa…`, `vcs.modified=false` |
| 2 | `make build` (WSL) | exit 0; `build/vpnmand` 5 303 209 B; `CGO_ENABLED=1`; `dynamically linked`, `libc.so.6`; `vcs=git`; `with debug_info, not stripped` |
| 3 | `make cross` (WSL) | exit 0; `build/vpnmand-linux-arm64` 5 029 219 B; `ELF … ARM aarch64, statically linked`, `with debug_info, not stripped`; build info `-trimpath=true`, `CGO_ENABLED=0`, `GOARCH=arm64`, `GOOS=linux`, `GOARM64=v8.0`, no `vcs` keys |
| 4 | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -o /tmp/t76/cross-makefile ./cmd/vpnmand` (Windows) | exit 0; 5 029 219 B; Go build ID `Nk_2BhocAjJuzMzf--kF/xhzL3f27oSgLZZ9b-7gH/…` — **same ID and byte-identical to the WSL `make cross` artifact** |
| 5 | Same command with `GOARM64` unset | binary **byte-identical**, identical build ID → `GOARM64=v8.0` is the default |
| 6 | `… go build -o cross-noflags ./cmd/vpnmand` (no `-trimpath`, no `-buildvcs=false`) | exit 0; 5 030 749 B; `vcs.revision` present, module pseudo-version present, `nm` 4 775 symbols (vs 4 774 with flags) |
| 7 | `… go build -trimpath -o cross-trimonly` | `-trimpath=true` present; `vcs.*` still present → the two flags act independently |
| 8 | `… go build -buildvcs=false -o cross-vcsonly` | `vcs.*` absent, module `(devel)`; 1 occurrence of the host path `C:/Users/user` (0 with `-trimpath`) |
| 9 | `go build -ldflags "-X main.Version=9.9.9" -o xtest.exe ./cmd/vpnmand && ./xtest.exe -version` | exit 0; prints `vpnmand 0.2.0-r3` → `-X` on a `const` is silently ignored |
| 10 | `go tool nm /tmp/t76/cross-makefile \| wc -l` | 4 774 symbols → binary is not stripped |
| 11 | `go help environment` (GOARM64 entry) | "For GOARCH=arm64 … Valid values are v8.0 (default), v8.{1-9}, v9.{0-5}" |
| 12 | `go test ./...` (WSL, via `make all`) | exit 0 — 17 packages `ok` |
| 13 | `go vet ./...` (WSL, via `make all`) | exit 0 |
| 14 | `make all` on Windows worktree | **fails at `fmt-check`** for 19 CRLF files under `internal/ubus` (see §8.1); the same target passes on Linux |
| 15 | `git diff --check` | exit 0 |
| 16 | `gofmt -l` on changed files (`analysis/76-…md`, `analysis/52-…md`) | not applicable (Markdown); no Go file changed |

Not run: `go test -race` (`-race` needs cgo and a C compiler; `CGO_ENABLED=0` here and no gcc on Windows — unchanged project limitation), OpenWrt SDK build, APK packaging, device execution, size/RSS measurement.

These are the audit-time results, before O-1/O-2/O-5/O-6 were applied. Final results for the implemented contract are in §13.5.

---

## 12. Files changed by this task

| File | Change |
|---|---|
| `analysis/76-project-build-flags-audit.md` | new — this report |
| `analysis/52-runtime-integration-plan.md` | §11.3 items 3 and 4 corrected: `CGO_ENABLED=0` for `vpnmand`, `-ldflags "-s -w"` demoted to an optional undecided optimization with a pointer to this report, and the `-X main.Version` claim replaced by the measured fact that `-X` is ignored for the `const` |

The audit itself changed documentation only. The follow-up that applied the owner's decisions changed `Makefile`, `go.mod` and the two documents; see §13.7. No Go source, packaged file, `AGENTS.md` or Xray document/configuration was modified; Xray build configuration is unchanged (§13.6).

---

## 13. Owner decisions applied (2026-12-02)

All work happened on `task-76-build-flags-audit`, on top of the audit commit, and was merged into `main` by a normal merge commit.

### 13.1 `Makefile` (O-1, O-2, O-4)

| Decision | Change |
|---|---|
| O-1 | The `build` (host) recipe now sets `CGO_ENABLED=0` explicitly as a command-environment assignment, so an inherited `CGO_ENABLED` from the developer shell or CI cannot change the result. |
| O-2 | New `STRIP_FLAGS ?= -s -w` variable, passed as `-ldflags "$(STRIP_FLAGS)"` to **both** `build` and `cross`. |
| O-4 | No `-buildid=` flag and no change to build-ID generation; the recipe does not touch it. |

The resulting recipes:

```make
STRIP_FLAGS ?= -s -w

build:
	@mkdir -p $(OUTDIR)
	CGO_ENABLED=0 $(GO) build -ldflags "$(STRIP_FLAGS)" -o $(OUT) $(PKG)

cross:
	@mkdir -p $(OUTDIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=$(GOARM64) \
		$(GO) build -trimpath -buildvcs=false -ldflags "$(STRIP_FLAGS)" -o $(OUTDIR)/$(BIN)-linux-arm64 $(PKG)
```

Flag propagation was verified, not assumed: `file` reports `stripped` and `go tool nm` reports `no symbol section` / `no symbols` for both artifacts, the host build info records `build -ldflags="-s -w"`, the Linux host binary is `statically linked` with `ldd` → `not a dynamic executable`, and the built binary still runs (`vpnmand 0.2.0-r3`). For the cross artifact Go does not repeat `-ldflags` in `go version -m`; there the stripping itself (`stripped`, no symbol section) is the evidence that the flags reached the linker.

### 13.2 `fmt-check` (O-5)

`fmt-check` no longer runs `gofmt -l .`. It walks `git ls-files '*.go'` (tracked files only, so build output and untracked scratch files are ignored) and compares `gofmt <file>` output against the same file with CRLF removed. Consequences:

* it does not rewrite any file in check mode;
* a Windows/CRLF checkout produces no phantom failures;
* real formatting differences are still reported, file by file;
* a file that `gofmt` cannot parse fails the check explicitly;
* it needs no `.gitattributes` change and no repository-wide newline policy change.

Measured on the Windows worktree (`core.autocrlf=true`, LF blobs, CRLF files): the old `gofmt -l .` reported 19 files under `internal/ubus`; the new check reports no differences, while a deliberately badly formatted temporary file was still detected. On Linux/WSL (LF checkout) `make all` passes with the same recipe.

### 13.3 Go version (O-6)

`go.mod` now declares `go 1.27.4` (was `go 1.22`).

Why this form and no `toolchain` line:

* Since Go 1.21 the `go` directive may carry a full version and is enforced as the **minimum required toolchain**: a build with an older toolchain refuses to start (it would attempt a toolchain switch only when `GOTOOLCHAIN` allows it). `go 1.27.4` therefore already pins exactly the version the project needs for the bundled upstream Xray.
* A `toolchain go1.27.4` line would add nothing: it is only a preferred-toolchain hint for when the `go` line is lower than the toolchain in use. With `go 1.27.4` the two would be identical, and `go mod tidy`/`go mod edit` would not add it.
* The directive is a real floor, not decoration: this was confirmed by reading `go.mod` back and by building with the only available toolchain (`go1.27.4`), which satisfies the floor exactly. No newer toolchain exists here to test the "newer is allowed" direction.

Measured Go versions: Windows `go1.27.4 windows/amd64`; WSL2 Ubuntu 24.04 `go1.27.4 linux/amd64`. `make all`, `make cross`, `go test ./...` and `go vet ./...` all succeed with this `go.mod`.

### 13.4 Size effect of O-2 (measured, same toolchain `go1.27.4`)

| Artifact | Before O-1/O-2 | After O-1/O-2 |
|---|---|---|
| Host, Windows `windows/amd64` | 5 353 984 B, not stripped | 3 636 736 B, `-s -w` |
| Host, WSL `linux/amd64` | 5 303 209 B, `CGO_ENABLED=1`, dynamically linked, not stripped | 3 485 856 B, `CGO_ENABLED=0`, statically linked, stripped |
| Cross, `linux/arm64` | 5 029 219 B, statically linked, not stripped | 3 408 032 B, statically linked, stripped |

Reproducibility is preserved: the arm64 binary built on Windows and the one built by `make cross` in WSL carry the **same Go build ID** (`FWRTN93PfBuzZPyhCSRc/e9XqrFsihwcpDmsO9Vb3/Qer7Ha29hrcBMWAH5Kib/KKWKXDwDsR8O3S4ftFkR`).

Stripping affects debuggability as stated: DWARF-dependent source-level debugging and external symbolization (`nm`, `objdump` symbols) are no longer available, while Go runtime metadata for function names and file/line in built-in stack traces is retained.

### 13.5 Final checks

| # | Command | Where | Result |
|---|---|---|---|
| 1 | `go test ./...` | Windows, `go1.27.4` | exit 0 — 17 packages `ok` |
| 2 | `go vet ./...` | Windows | exit 0 |
| 3 | `go test ./...` (via `make all`) | WSL, `go1.27.4` | exit 0 — 17 packages `ok` |
| 4 | `go vet ./...` (via `make all`) | WSL | exit 0 |
| 5 | `make all` | WSL | exit 0 — `fmt-check`, `vet`, `test`, `build` all pass |
| 6 | `make cross` | WSL | exit 0; `build/vpnmand-linux-arm64` 3 408 032 B, `ARM aarch64, statically linked, stripped` |
| 7 | `make build` (as part of `make all`) | WSL | exit 0; `build/vpnmand` 3 485 856 B, `x86-64, statically linked, stripped`, `ldd` → `not a dynamic executable` |
| 8 | `go version -m` and `file` on both artifacts | WSL | host: `CGO_ENABLED=0`, `-ldflags="-s -w"`, `statically linked, stripped`; cross: `-trimpath=true`, `CGO_ENABLED=0`, `GOARCH=arm64`, `GOOS=linux`, `GOARM64=v8.0`, no `vcs` keys, `stripped` (Go does not repeat `-ldflags` for cross builds) |
| 9 | `go tool nm build/vpnmand-linux-arm64` | WSL | `no symbol section`, `no symbols` |
| 10 | `./build/vpnmand -version` | WSL | `vpnmand 0.2.0-r3` — the stripped build runs |
| 11 | new `fmt-check` logic over `git ls-files '*.go'` | Windows CRLF worktree | no differences; old `gofmt -l .` reported 19 phantom files |
| 12 | negative control: badly formatted file through the same comparison | Windows | difference detected |
| 13 | `git diff --check` | Windows | exit 0 |
| 14 | `CGO_ENABLED=1` environment override | not applied — the recipe's command-environment assignment wins by construction | — |
| 15 | `go build` with `go.mod` at `go 1.27.4` | Windows and WSL, `go1.27.4` | exit 0 |

Not run (unchanged limitations): `go test -race` (needs cgo + a C compiler), OpenWrt SDK build, APK packaging, target execution, RSS measurement. No claim is made that an APK was built or validated on the target SDK.

### 13.6 Xray exclusion after the change

No Xray source, version, commit, registry/variant (D-15) or build configuration was touched. `analysis/73-xray-build-comparison.md` was not edited; `analysis/52` §11.3.1 (own Xray build) and §11.6 were not edited. The `-s -w` decision applies to `vpnmand` only and was not copied to Xray; Xray keeps its own recorded flags, which are a separate decision. The `Makefile` still contains no Xray rules.

### 13.7 Files changed by the follow-up

| File | Change |
|---|---|
| `Makefile` | `CGO_ENABLED=0` on the host `build`; `STRIP_FLAGS ?= -s -w` passed to `build` and `cross`; line-ending independent `fmt-check` over tracked Go files |
| `go.mod` | `go 1.22` → `go 1.27.4`; no `toolchain` directive, no dependencies |
| `analysis/76-project-build-flags-audit.md` | this section plus the corrected stripping statement, dispositions and the updated flag tables |
| `analysis/52-runtime-integration-plan.md` | §2.1 module row now `go 1.27.4`; §11.3 item 3 now records `CGO_ENABLED=0`, `-s -w`, the corrected stripping statement and the Go version |

O-3 (version injection through `-X`) was **not** implemented: `main.Version` stays a `const`, `-X` is still ignored, and no version-injection flag was added to the recipe.

## 14. Task 226 owner clarification — artifact separation and version progression (2026-12-29; D-57/D-59)

- **Official APK vs Test Build.** The SDK APK packaging path is used only for an official release. A Test Build is not an APK: it is produced and installed only by the non-APK Test Build path (`tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh`). No Test Build may be packaged, named, documented or treated as a release APK; never run SDK APK packaging for a Test Build. Official APK lifecycle (`packaging/vpnmanager/Makefile` hooks) is not changed for Test Build convenience.
- **Version vs release/revision.** Before any version change inspect source/package metadata, tags/releases, version history and project rules. Keep monotonic Unix-like version progression; never reuse, repeat or decrease a version. `PKG_VERSION` (application version) and `PKG_RELEASE` (package release/revision) are distinct and must agree across source metadata, package metadata and documentation. Test Build IDs are not official package versions and never increment `PKG_RELEASE`. Follow the existing project scheme without inventing a replacement without owner approval.
- The owner requirements D-57/D-59 are recorded in `analysis/14` §21; they do not alter the approved build flags of §13.
