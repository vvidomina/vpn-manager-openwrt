# Document 78. Xray build integration and two-stage verification

Status: **Stage 1 complete — `Build-verified` and `Host-verified`, re-run after the
audit corrections of §10. Stage 2 `BLOCKED` pending an owner decision on the
Windows/WSL2 network path.**
Date: 2026-12-04 (revision 3; revision 1 was 2026-12-03, revision 2 the audit
corrections of §10, revision 3 the final audit corrections of §10.7).
Branch: `task-78-xray-build-integration`, based on `main`
`c34cea15202f06fa5e46fb43cb10b9ab3aef01a1`.
Scope: build the approved full upstream Xray for two architectures and verify the
Xray engine without the router. Xray Manager, subscription import, the config
compiler, network policy and APK packaging are **not** part of this document.

Status vocabulary is kept separate, as required by `AGENTS.md` §7:

| Level | Result | What it covers |
|---|---|---|
| `Build-verified` | **yes** | ARM64 and AMD64 built reproducibly from one pinned tree, provenance and static checks recorded, rebuild repeated after the audit corrections |
| `Host-verified` | **yes** | AMD64 client ↔ server transfers through the built binary, complete configuration matrix, `ObservatoryService` call |
| `Router-verified` | **no — BLOCKED** | No process was ever run on the AX3000T; the reason is technical, not a test failure |

`Router-verified` is not implied by anything below.

---

## 1. Pinned upstream and provenance

| Item | Value |
|---|---|
| Repository | `https://github.com/XTLS/Xray-core` |
| Tag | `v26.11.9` |
| Commit | `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` |
| Tag → commit | verified with `git ls-remote refs/tags/v26.11.9` on 2026-12-04 |
| Commit signature | GitHub API reports `verified: true`, `reason: valid`; **no local GPG verification** (public key unavailable), so the provenance claim is limited to that API statement |
| Source archive | `Xray-core-v26.11.9.tar.gz`, 1 318 102 bytes |
| Archive SHA-256 | `d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d` |
| Compare with `analysis/73` | **matches** the value recorded there |
| Registry | standard full `main/distro/all`, unmodified |

The archive SHA-256 was computed locally when the source was first pinned in
`analysis/73` and was recomputed here after the re-download. Upstream publishes no
checksum for that source archive, so it is **not** an official upstream checksum;
it is a local reproducibility control. A mismatch is a hard stop in
`tools/xray/fetch-upstream.sh`; the pinned value is never replaced automatically.

No release binary, no `xray-core` feed package, no fork, no local patch, no custom
registry and no feature-removal patch was used at any point.

### 1.1. OpenWrt SDK

| Item | Value |
|---|---|
| File | `openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64.tar.zst` |
| Size | 252 756 332 bytes |
| SHA-256 | `1c04ac47bdfc361d6aab299eb520d570e368013dedcb8d29cf39dc7168ae642e` |

The checksum matches `analysis/52` §11.2. Because the build uses
`CGO_ENABLED=0`, Xray is compiled by the Go toolchain and **does not use the GCC
from this SDK**; the SDK identifies the target environment (OpenWrt 25.12.6,
`mediatek/filogic`, `aarch64_cortex-a53`, musl) and remains mandatory for the
later APK package task.

---

## 2. Build contract and commands

Both architectures were built from **one** extracted source tree, with one Go
toolchain and one flag set. Only `GOOS`, `GOARCH` and `GOARM64` differ.

```
CGO_ENABLED=0 GOOS=linux GOARCH=amd64              GOTOOLCHAIN=local \
  go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/wsl2-amd64/xray ./main
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 GOTOOLCHAIN=local \
  go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/openwrt-arm64/xray ./main
```

* Go `1.27.4` (verified: `go version` → `go1.27.4 linux/amd64`); `GOTOOLCHAIN=local`
  prevents a silent toolchain download.
* Not used by design: `-gcflags`, `-buildid=`, `-X`, build tags, any local patch.
  The flags recorded in `analysis/73` (`-gcflags="all=-l=4"`, `-X core.build`,
  `-s -w -buildid=`) are historical and were deliberately **not** reused.
* `-trimpath` and `-buildvcs=false` remove the build directory and VCS state from
  the artifact, which is what makes the result reproducible.
* The archives in `analysis/73` were not consulted for flags; that report is
  history, not the current contract.

Two helper properties of the source were checked while building: `go.mod` declares
`go 1.27`, and `main/main.go` imports `main/distro/all`, so the standard build
command includes the full registry.

---

## 3. Static verification

| Property | openwrt-arm64 | wsl2-amd64 |
|---|---|---|
| `file` | `ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped` | `ELF 64-bit LSB executable, x86-64, statically linked, stripped` |
| Interpreter (`readelf -l` INTERP) | none | none |
| `ldd` | not a dynamic executable | not a dynamic executable |
| `.symtab` | absent (`-s -w` applied) | absent (`-s -w` applied) |
| Go build metadata | `go1.27.4`, `path github.com/xtls/xray-core/main`, `mod (devel)`, no VCS keys | same |
| Size | 30 015 648 B | 32 260 256 B |
| SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` | `a16afe3ab9d10bb06c06f4a7a7d4747d65e60c8ea367971ac0dda7a7df000771` |
| `xray version` | — (not executed on x86 host) | `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/amd64)` |

Both binaries were rebuilt from the freshly fetched tree during the re-runs of
§10 and §10.7 and produced the same sizes and checksums as in revision 1.

Every property in the table above is **asserted**, not just printed: since
revision 3 `verify-static.sh` exits non-zero when the class is not `ELF64`, the
byte order is not little-endian, the machine does not match the target's
`goarch`, a `PT_INTERP` segment exists, a `.symtab` section exists, the build
metadata does not report the pinned toolchain and the `main` package path, or the
size/SHA-256 cannot be computed. Each command the result depends on is
status-checked and no result is derived through a pipeline (§10.7).

The ARM64 binary is a static, stripped aarch64 ELF: it has no dynamic loader and
no external runtime library dependency, so the musl version of the target
firmware is not a runtime prerequisite for it. It was **not** executed: running it
would require emulation, which this task does not include.

Presence of the full registry is evidenced by the build (`main/distro/all`
imported, no tags, no patch) and by the functional matrix in §4: VMess, Trojan,
Shadowsocks, WireGuard, SOCKS, HTTP, Hysteria and the TPROXY inbound all load and
six of them carry real traffic.

### 3.1. Reproducibility

A second build was produced in a clean directory from a freshly extracted copy of
the same archive (`tools/xray/repro-check.sh`), twice: once in revision 1 and once
during the re-run of §10, in a directory that was re-created only after its
ownership marker was verified.

| Target | First build | Clean rebuild | Result |
|---|---|---|---|
| openwrt-arm64 | `1d2987a9…1a54ca` | `1d2987a9…1a54ca` | byte-identical |
| wsl2-amd64 | `a16afe3a…000771` | `a16afe3a…000771` | byte-identical |

Commands, toolchain, environment variables and both checksums are recorded in
`tools/xray/manifest.json`.

---

## 4. Configuration matrix

`tools/xray/matrix.json` declares the mandatory matrix: per scenario the required
config roles, the server and SOCKS ports, the transport and whether the scenario
is part of the host-to-host set. The renderer and both verifiers read it, so a
declared config that is missing from disk is a failure rather than a quiet gap.

Every scenario has its own minimal config; all listeners bind `127.0.0.1`. Each
config was validated with the real built binary:

```
xray run -test -c <path>
```

**23 required configs: 23 PASS, 0 FAIL, 0 SKIP; 0 extra configs.** Validation is
configuration acceptance only — it is not evidence of a working connection.

| Scenario | Server + client config | `run -test` | Real transfer |
|---|---|---|---|
| VLESS + REALITY + XHTTP | yes | PASS | PASS |
| VLESS + REALITY + RAW/TCP + Vision | yes | PASS | PASS |
| VLESS + TLS + XHTTP | yes | PASS | PASS |
| VLESS + gRPC + TLS | yes | PASS | PASS |
| VMess + WebSocket + TLS | yes | PASS | PASS |
| Trojan + TLS | yes | PASS | PASS |
| Hysteria v2 (native Xray, UDP/QUIC) | yes | PASS | PASS |
| Shadowsocks | yes | PASS | config only |
| WireGuard outbound | client only | PASS | config only |
| SOCKS | yes | PASS | config only |
| HTTP | yes | PASS | config only |
| TPROXY components (`dokodemo-door` + `sockopt.tproxy`) | server only | PASS | not applicable |
| `ObservatoryService` + `api.listen` | single config | PASS | see §6 |

The TPROXY entry is rendered from `configs/tproxy.server.json` and is part of the
23. In revision 1 the renderer looked for `tproxy.server.json`/`tproxy.client.json`
while the repository held a single `tproxy.json`, so the scenario was silently
never rendered or tested. The template is now named for its role, is declared in
`matrix.json`, and both verifiers require it. It remains a syntax/module check
only: no nftables table, `ip rule`, `ip route`, `fwmark` or interface was created,
no traffic was redirected and no system network setting was touched.

Completeness was tested negatively as well: with `configs/server/tproxy.json`
temporarily moved away, `verify-configs.sh` reported
`SKIP server/tproxy.json (required config is missing: this is a failure)`,
`required PASS: 22 FAIL: 0 SKIP: 1` and exited 1. Restoring the file returned
23/23 and exit 0.

Notes on the extra capabilities: Shadowsocks, WireGuard, SOCKS, HTTP and
Hysteria2 exist in the full upstream build and their configurations load. That is
**not** a statement that VPN Manager v1 supports them. Task 134 (2026-12-14)
extends D-04 with Hysteria2 and `hysteria2://` / `hy2://` import; that work is
documented in `analysis/134` and does not change the Task 78 evidence here.

---

## 5. Host-to-host verification (AMD64)

Topology, entirely inside WSL2 and entirely on loopback:

```
curl → socks5h://127.0.0.1:<socks> → Xray client → Xray server → 127.0.0.1:19090 (HTTP test server)
```

The mandatory set is the seven scenarios with `host_test: true` in
`matrix.json`. A 4 MiB random payload was fetched three times per scenario and
compared by SHA-256 with the served file. No LAN/WAN listener existed, no external
address was used, no real subscription or credential was involved.

| Scenario | Runs | Bytes | SHA-256 match | Time (run 1 / 2 / 3) |
|---|---|---|---|---|
| VLESS + REALITY + XHTTP | 3/3 | 4 194 304 each | yes | 4.691 s / 0.155 s / 0.087 s |
| VLESS + REALITY + RAW/TCP + Vision | 3/3 | 4 194 304 each | yes | 4.592 s / 0.032 s / 0.037 s |
| VLESS + TLS + XHTTP | 3/3 | 4 194 304 each | yes | 0.050 s / 0.056 s / 0.047 s |
| VLESS + gRPC + TLS | 3/3 | 4 194 304 each | yes | 0.069 s / 0.046 s / 0.045 s |
| VMess + WebSocket + TLS | 3/3 | 4 194 304 each | yes | 0.042 s / 0.047 s / 0.044 s |
| Trojan + TLS | 3/3 | 4 194 304 each | yes | 0.044 s / 0.042 s / 0.042 s |
| Hysteria v2 over UDP/QUIC | 3/3 | 4 194 304 each | yes | 0.138 s / 0.115 s / 0.119 s |

The timings are from the revision 3 re-run; revisions 1 and 2 produced the same
counts and the same pass/fail results with slightly different numbers.

**7 mandatory scenarios: 7 PASS, 0 FAIL, 0 SKIP.** All transfers returned HTTP
200. After every scenario both test processes were signalled by PID, verified gone
*and* their listeners verified closed; at the end of the run the TCP ports 19090,
19091, 18443–18449 and 10801–10807 and UDP port 18449 were all free.

Completeness was tested negatively as well: with `configs/client/hysteria2.json`
temporarily moved away, `host-tests.sh` reported
`FAIL hysteria2 (mandatory config missing; this scenario is required)`,
`mandatory scenarios: 7 PASS: 6 FAIL: 1 SKIP: 0` and exited 1. A missing mandatory
config can no longer appear as a skip.

Honest reading of the numbers:

* Throughput in the log (32 000–148 000 KiB/s) is loopback memory bandwidth, not a
  network measurement. It says the tunnel works, not how fast the product will be.
* The ~4.6–5.0 s first run of the two REALITY scenarios is first-tunnel setup
  inside this environment (REALITY plus uTLS plus first XHTTP session); the
  following runs of the same scenario took 28–46 ms. This is a local observation,
  not a claim about router latency.
* Hysteria v2 runs use the native Xray configuration (`protocol: hysteria`,
  `version: 2`, transport `hysteria`) and carry TCP payload inside the QUIC/UDP
  transport. The server socket was confirmed listening as UDP on `127.0.0.1:18449`
  during the test. This proves a real QUIC exchange; it does not test SOCKS5 UDP
  association.
* TLS scenarios keep verification enabled (`allowInsecure: false`). The generated
  self-signed certificate is pinned per client through
  `tlsSettings.certificates` with `usage: verify`, so the handshake is genuinely
  validated against that certificate rather than skipped.

### 5.1. Two upstream behaviours found and handled

These are findings about the pinned version, recorded because they affect both
this verification and any later Xray Manager integration:

1. **Private destinations are blackholed by default.** For inbounds named
   `vless`, `vmess`, `trojan`, `hysteria`, `wireguard`, `masque` and
   `shadowsocks*`, the `freedom` outbound applies a default final rule that blocks
   private IP ranges, logging `target blocked by a finalrule … blackholing
   connection`. This is SSRF protection and it stopped a loopback test topology
   until the test servers were given an explicit
   `finalRules` entry allowing `127.0.0.0/8`. Product traffic goes to public
   addresses, so this does not change the approved design, but it must be known
   before writing the real Xray Manager configuration.
2. **The API endpoint is configured with `api.listen`.** A `dokodemo-door`
   inbound tagged `api` is treated as an ordinary inbound in this version and its
   traffic is routed to the default outbound, which makes the gRPC call fail with
   `DeadlineExceeded`. The working form is
   `"api": {"tag": "api", "listen": "127.0.0.1:<port>", "services": ["ObservatoryService"]}`.

Deprecation warnings emitted by the binary itself, recorded as observations (no
project decision follows from them): Trojan without Flow, VMess without forward
secrecy, WebSocket transport, gRPC transport, Shadowsocks without forward
secrecy. The approved v1 protocol set is unchanged.

---

## 6. ObservatoryService

Verified on the AMD64 binary, with the API listener bound to `127.0.0.1:18085`
only and the observatory probe URL pointing at the local test server, so no
external probe was performed.

The client is a small program using the upstream generated stubs
(`app/observatory/command`) from the verified source tree — no alternative API was
introduced. Real call result from the revision 3 re-run:

```json
{
  "status": [
    {
      "outbound_tag": "probe-target",
      "alive": true,
      "delay_ms": 6,
      "last_error_reason": "",
      "last_seen_time": 1796407694,
      "last_try_time": 1796407694,
      "health_ping_all": 0
    }
  ]
}
```

The delay is a local HTTP probe measurement and varies between runs (6–108 ms in
the runs recorded here); it is not a network latency claim.

So the service is registered, the `ObservatoryService` gRPC method answers, and
the response carries the expected fields and a real measurement.

The client's exit status is now captured explicitly and the script fails when the
call fails or returns no data; in revision 1 the client was piped into `tee`, so a
failed gRPC call could have been reported as success.

Limitations: the probe target is a local HTTP server, not a real VLESS server, and
nothing was run on ARM64. **No ARM64 runtime claim is made** for
`ObservatoryService` or for any other Xray behaviour.

---

## 7. Stage 2 (AX3000T) — read-only preflight and BLOCKED status

Status: **BLOCKED**. No connection was made to the router and no device action
was performed in this task, before or after the audit corrections.

Read-only environment inspection only:

| Item | Observed |
|---|---|
| Windows | 10.0.26100.9711 |
| WSL | 3.0.5.0, kernel 6.18.58.1-1, `Ubuntu-24.04`, WSL2 |
| WSL networking mode | NAT (`.wslconfig` contains only `[wsl2] swap=0`; no `networkingMode`) |
| WSL address | `eth0 172.20.20.233/20` |
| Windows side | LAN `192.168.1.132`; WSL vEthernet `172.20.16.1` |
| Windows Firewall | domain, private and public profiles all **ON** |
| Hyper-V firewall | `{40E0AC32-…}` `Enabled: NotConfigured`; cmdlet present |
| Happ | installed under `%LOCALAPPDATA%\Happ`, **not running**; version, mode and Kill Switch state could not be read without launching it |

Conclusion: with NAT the router cannot reach a service listening inside WSL2.
Reaching the `127.0.0.1`-bound test server from the LAN would require, at minimum,
a Windows `netsh interface portproxy` rule plus an inbound firewall rule — and
portproxy is TCP only, so Hysteria over UDP/QUIC could not be carried that way.
Mirrored networking would be the correct transport for both protocols, but it
changes the host network mode of the whole WSL instance and is therefore an owner
decision, not an implementer's choice.

### 7.1. Plan proposed to the owner (not executed)

If stage 2 is approved, the following plan is the smallest one that reaches the
router safely. It needs the owner's explicit approval, including the choice
between option A and option B.

**Option A — mirrored networking (both TCP and UDP).**
1. Owner approves adding `networkingMode=mirrored` to `C:\Users\user\.wslconfig`.
2. WSL restart by the owner; verify the WSL address becomes reachable from the LAN.
3. Server binds the PC's LAN address `192.168.1.132:18443-18449`, never `0.0.0.0`.
4. One inbound firewall rule per test port, source restricted to the router's LAN
   IP, TCP 18443-18448 and UDP 18449; no blanket Allow rule.
5. Then the seven scenarios of §5 are repeated with the ARM64 client.

**Option B — TCP only over portproxy.**
1. `netsh interface portproxy` for TCP 18443-18448 to the WSL address, plus the
   same source-restricted firewall rules.
2. Scenarios 1-6 are repeated; **Hysteria stays unverified** and is reported as
   such. No UDP tunnel over a TCP portproxy is attempted.

**Client side (identical for both options).**
1. Copy only the ARM64 binary and the rendered client config to a unique
   `/tmp/task78-<token>/` directory; nothing is installed into `/usr/bin`,
   `/etc` or `/overlay`.
2. Client SOCKS inbound stays on `127.0.0.1`; no TUN, TPROXY, nftables, `ip rule`,
   `ip route`, UCI, DNS or device-traffic redirection.
3. Before copying: verify the AArch64 ELF header, that every inbound listens on
   `127.0.0.1` and that a SOCKS inbound exists, that `/tmp` has at least 32 MiB
   free and MemAvailable at least 64 MiB, that the target directory does not
   exist, and that no process named `xray` is running; if one is found, stop and
   report instead of touching it.
4. Each process is identified by PID, executable path, command line, start time
   and the ownership marker before being signalled. `killall xray`, bulk `/tmp`
   deletion and touching unknown processes remain forbidden.
5. After the run: targeted cleanup of the created processes and directory, then a
   check that both are gone; on any ambiguity the data is preserved and the
   script fails.

`tools/xray/router-tier2/prepare.sh` and `cleanup.sh` implement these client-side
rules. They have **never been executed on a device**; they were exercised only by
`router-tier2/selftest.sh` on the build host (§10.6).

---

## 8. Artifacts added to the repository

| Path | Purpose |
|---|---|
| `tools/xray/upstream.lock.json` | pinned tag, commit, archive checksum, SDK checksum, toolchain, flags |
| `tools/xray/matrix.json` | mandatory config and host-test matrix; ports and required roles |
| `tools/xray/fetch-upstream.sh` | verify tag→commit and archive checksum, ownership-safe extraction |
| `tools/xray/build.sh` | build both targets from one tree, pinned flags, status-preserving logs |
| `tools/xray/repro-check.sh` | rebuild in a clean directory and compare checksums |
| `tools/xray/verify-static.sh` | asserted ELF class/byte order/machine, no PT_INTERP, no .symtab, build metadata, size, SHA-256 |
| `tools/xray/verify-configs.sh` | `xray run -test` over the mandatory matrix, PASS/FAIL/SKIP, hard completeness gate |
| `tools/xray/render-configs.py` | materialise configs with locally generated secrets, ownership-checked output |
| `tools/xray/configs/*.json` | loopback-only templates, no secrets |
| `tools/xray/host-tests.sh` | real loopback transfers, completeness and port-release checks |
| `tools/xray/observatory-check.sh` | real `GetOutboundStatus` call with captured exit status |
| `tools/xray/testdata/observatory-client/main.go` | gRPC client on the upstream stubs |
| `tools/xray/testdata/tls-masquerade.py` | loopback TLS destination for REALITY |
| `tools/xray/router-tier2/{prepare,cleanup}.sh` | guarded stage-2 helpers, never executed on a device |
| `tools/xray/router-tier2/selftest.sh` | local demonstration of the stage-2 safety rules |
| `tools/xray/manifest.json` | machine-readable record of §1–§6 and §10 |
| `analysis/78-xray-build-integration.md` | this report |

Not committed, by design: the Xray binaries, the source archive, generated
secrets, TLS keys/certificates, logs and the work directory.

---

## 9. What is verified and what is not

Verified (`Build-verified`): pinned provenance, archive checksum, both binaries
built from one tree with the approved flags, static properties, byte-identical
rebuild, repeated after the corrections.

Verified (`Host-verified`, AMD64 only): 23/23 required configurations accepted by
the real binary, including TPROXY; real transfers with checksum equality for
VLESS+REALITY+XHTTP, VLESS+REALITY+TCP+Vision, VLESS+TLS+XHTTP, VLESS+gRPC+TLS,
VMess+WS+TLS, Trojan+TLS and Hysteria v2 over QUIC; real
`ObservatoryService.GetOutboundStatus` response; clean process and listener
teardown.

Not verified:

* any ARM64 execution — the target binary was never run, on the router or under
  emulation;
* `ObservatoryService` on the target build;
* real interoperability with a server outside this machine (all tests are in-process
  on loopback);
* TPROXY behaviour — only module/syntax presence, never interception;
* SOCKS5 UDP association;
* Hysteria v2 against a third-party implementation;
* performance, RSS and CPU on the AX3000T;
* Stage 2 in any form.

No document, build or host test raises the Xray runtime status beyond
`Build-verified`/`Host-verified`; the router level remains untouched.

---

## 10. Audit corrections (revision 2)

Each item lists the defect, the change and the evidence that it is fixed.

### 10.1. Build errors could be masked

`build.sh` and `repro-check.sh` ran `go build ... | tee`. In POSIX `/bin/sh` a
pipeline reports the status of its last command, so a failed build could exit 0.
Both now run the build inside a subshell whose output goes to the log file, keep
the exit status in a variable, print the log and abort with
`FAIL: go build for <target> exited <n>`. `verify-static.sh` (evidence block) and
`observatory-check.sh` (gRPC client) had the same pattern and were changed the
same way; `verify-configs.sh` already used a status-checked command substitution.

Evidence: a copy of `build.sh` with `BUILD_PKG=./main/nonexistent` exited 1 with
`stat …/main/nonexistent: directory not found` and
`FAIL: go build for openwrt-arm64 exited 1`; the same mutation in
`repro-check.sh` exited 1 with `FAIL: rebuild of openwrt-arm64 failed (go build
exit 1)`. The unmodified scripts then rebuilt both targets successfully with the
same checksums as before.

### 10.2. TPROXY was never rendered or tested

The renderer expected `tproxy.server.json`/`tproxy.client.json` while the
repository held `tproxy.json`, so the scenario was skipped silently. The template
is renamed to `tproxy.server.json`, declared in `matrix.json` with role `server`,
and both verifiers now require it. Result: the mandatory matrix grew from 22 to
23 configs and TPROXY is `PASS` in `xray run -test`. No interception, firewall,
nftables or routing change was made.

### 10.3. Missing configs could be skipped

`verify-configs.sh` and `host-tests.sh` iterated over whatever files existed and
reported a missing one as `SKIP` while still exiting 0. `matrix.json` now declares
the required roles, and both scripts fail on a missing required config, reporting
`PASS / FAIL / SKIP` counts and requiring `SKIP = 0`. Configs rendered but not
declared are tested and counted separately as `extra`. Evidence in §4 and §5.

### 10.4. Destructive directory handling

`fetch-upstream.sh`, `render-configs.py`, `repro-check.sh` and
`observatory-check.sh` deleted existing directories unconditionally
(`rm -rf`, `shutil.rmtree`). They now require an ownership marker
(`.task78-source` for the extracted tree, `.task78-owner` for the rest) and stop
with a message when the marker is missing. The renderer removes only the JSON
files, the marker and (in `secrets/`) the TLS key pair it generated, one file at a
time, and refuses to touch any other entry. `fetch-upstream.sh` extracts into a
private `mktemp` directory and moves the finished tree into place.

Evidence: pointed at the revision-1 work directory, all four tools exited 1 with
their refusal messages and deleted nothing
(`ABORT: … already exists and is not identifiable as this task's extraction`,
`… exists without this task's ownership marker`, `… exists and has no task-78
ownership marker`, `ABORT: … is not marked as task 78 data`). The operator then
moved the six pre-existing directories to
`~/work/task78-work/legacy-unowned-20261204` (moved, not deleted) and every tool
completed normally on re-run.

### 10.5. Stage-2 helpers trusted the token and the approval line

`prepare.sh` treated an `APPROVED-BY-OWNER:` line as sufficient, did not check the
binary architecture, did not check the listener addresses and did not check
resources; its "no xray running" check matched any command line containing
`xray`, including the helper's own path. `cleanup.sh` matched processes by path
substring in `exe`+`cmdline` and then deleted the directory outright.

Now:

* `prepare.sh` validates the plan structure (`TOKEN`, `BIND: 127.0.0.1`,
  `ROLLBACK`), states explicitly that the approval line is a record and not proof,
  reads the ELF header itself (64-bit, little-endian, `e_machine == 0xb7`), checks
  every inbound listener and the SOCKS inbound (python3 or `jsonfilter`, otherwise
  it refuses), requires 32 MiB free in `/tmp` and 64 MiB `MemAvailable`, detects an
  existing `xray` by `/proc/*/comm`, and writes an ownership marker with the token,
  the binary checksum and the creation time. It starts no process.
* `cleanup.sh` requires the marker with the same token and a valid creation time;
  it considers a process to be this test's only when the PID resolves to exactly
  `<dir>/xray`, the first `cmdline` argument is exactly that path, and the start
  time from `/proc/<pid>/stat` plus `btime` is not earlier than the recorded
  creation time; it re-verifies before `SIGKILL`; it refuses to remove the
  directory when it contains anything beyond the files the test creates, when a
  process still matches, or when the path is a symlink or not owned by the user.

Evidence: `router-tier2/selftest.sh` on the build host, 22 checks, 22 PASS, 0
FAIL — refusals for a missing approval line, a missing `BIND`, a missing rollback,
a mismatched token, an x86-64 binary, a `0.0.0.0` inbound, a config without
SOCKS, an existing test directory, an unmarked directory; and positive cases
showing that `prepare.sh` starts nothing, that a decoy process which only mentions
the path is not killed, and that a process with verified identity is terminated
and its directory removed. No router was contacted and no socket was opened.

### 10.6. Re-run

After the corrections the whole stage-1 sequence was executed again from the
pinned archive: `fetch-upstream.sh` → `build.sh` → `verify-static.sh` →
`repro-check.sh` → `render-configs.py` → `verify-configs.sh` → `host-tests.sh` →
`observatory-check.sh` → `router-tier2/selftest.sh`. All exited 0. Binary
checksums, sizes, reproducibility results, matrix counts and the observatory
response in §3–§6 are from this run. Repository checks (`go vet ./...`,
`go test ./...`, `make fmt-check`, `git diff --check`) are recorded in the task
report to the owner.

Stage 2 remains `BLOCKED` for the reason in §7; the audit corrections did not
change and could not change that, because it depends on the host network mode.

### 10.7. Final audit corrections (revision 3)

**1. `verify-static.sh` recorded evidence but asserted nothing.** The script ran
`readelf -h | grep`, `readelf -l | grep` and similar pipelines whose exit status
belonged to `grep`, and an aborted command was the only failure mode. It now
derives every decision from a status-checked command and fails on the first
violation, with the reason written to the log:

* `ELF64` class; little-endian byte order; the machine expected for the target's
  `goarch` from `upstream.lock.json` (`AArch64` for arm64,
  `Advanced Micro Devices X86-64` for amd64 — the exact text binutils prints);
* no `INTERP` program header (static linkage);
* no `.symtab` section (stripped by `-s -w`);
* `go version -m` succeeds and reports the pinned `go1.27.4` and the
  `github.com/xtls/xray-core/main` package path;
* `stat` and `sha256sum` succeed and the digest is 64 hexadecimal characters.

Every command is captured into a variable with `|| fail`, and nothing is carried
through a pipe to decide PASS; `ldd` and `file` remain informational only.

Tests — positive: both real binaries pass all checks (`exit 0`). Negative, on
temporary copies in an isolated `WORK_DIR`, with the ARM64 build left valid in its
slot so that only the injected defect can fail:

| Injected defect (in the `wsl2-amd64` slot) | Result |
|---|---|
| ARM64 binary (wrong architecture) | `exit 1`, `FAIL: wsl2-amd64: ELF machine is 'AArch64', expected 'Advanced Micro Devices X86-64'` |
| `/bin/ls` (dynamically linked x86-64) | `exit 1`, `FAIL: wsl2-amd64: a dynamic interpreter (PT_INTERP) is present` |
| Go binary built without `-s -w` (`.symtab` present) | `exit 1`, `FAIL: wsl2-amd64: .symtab is present; the binary was not stripped by -s -w` |

No build parameter, version or registry was changed.

**2. `cleanup.sh` accepted any `*.log`.** The wildcard is gone: only the exact
names `xray`, `client.json`, `plan.txt` and `.task78-owner` are removable, and a
symbolic link or a directory of any name stops the cleanup. The ownership
marker, token, owner-uid and process-identity checks are unchanged, as is the
re-verification of identity before `SIGKILL`.

Self-test additions: an unexpected `important.log` → refusal, file and directory
preserved; an unexpected `extra-dir/` → refusal, directory preserved; an
unexpected symbolic link → refusal, link preserved. The start-time check is
exercised separately: with the marker's `created` moved one hour into the future,
a running process whose `exe` and `cmdline` match is not treated as this test's
and is left running.

**3. `prepare.sh` relied on the caller's umask.** It now sets and then verifies the
modes explicitly: test directory `0700`, `xray` `0700`, `client.json`, `plan.txt`
and the ownership marker `0600`. If a mode cannot be set or does not read back as
expected, the run fails and removes only the directory it has just created.

Tests — positive with `umask 000`: directory `700`, `xray` `700`, `client.json`
`600`, `plan.txt` `600`, marker `600`; no Xray process started and no new
listening socket. Negative with a `chmod` stub on `PATH` that always fails:
`exit 1`, `FAIL: could not set mode 0700 on /tmp/task78-permfailcase`, and the
partial directory removed. `router-tier2/selftest.sh` also verifies the five modes
on its normal prepare path.

**Re-run after these corrections.** The full stage-1 sequence was executed again
and every step exited 0: 23/23 configs accepted, 7/7 mandatory host scenarios
with matching checksums, byte-identical rebuild for both targets, both binaries
passing the asserted static checks, real `GetOutboundStatus` response, and 39/39
stage-2 self-test checks. `main` was not modified, no stage-2 action was taken and
the router was not contacted.

### 10.8. Additional cleanup hardening (revision 4)

Two ways for `cleanup.sh` to delete data it had not verified remained:

**1. Hidden names beginning with two dots were never inspected.** The content
check enumerated `"$dir"/*` and `"$dir"/.[!.]*`; the second glob requires a dot
followed by a non-dot, so a name such as `..important` matched neither and the
following `rm -rf` removed it with the directory. Measured on the build host: with
`..important` present the old glob pair produced no match at all, while
`find "$dir" -mindepth 1 -maxdepth 1 -print` lists it. The check now uses
`find "$TEST_DIR" -mindepth 1 -maxdepth 1 ! -name xray ! -name client.json
! -name plan.txt ! -name .task78-owner -print`; a non-empty result aborts before
anything is removed. `-mindepth 1 -maxdepth 1` never lists the directory itself,
never descends into a sub-directory and never follows a symbolic link, so the
enumeration cannot leave `$TEST_DIR`. If `find` is unavailable the script aborts
instead of assuming the directory is clean.

**2. An allowed name was accepted regardless of the object's type.** The name
list is now a second gate: every existing entry among `xray`, `client.json`,
`plan.txt` and `.task78-owner` must be a regular file. The explicit `-L` refusal
of symbolic links is kept (because `test -f` follows symlinks), and FIFOs,
sockets, devices and directories are refused by the `-f` test.

Removal was narrowed as well: the four verified names are deleted individually
and the directory is then removed with `rmdir`, so an entry that appears between
the check and the deletion makes `rmdir` fail instead of being removed
recursively.

Tests. `router-tier2/selftest.sh` gained two cases, both starting from a directory
created by the real `prepare.sh`:

* `..important` added -> `ABORT: ... contains entries this test did not create;
  leaving everything in place`; `..important`, `xray`, `client.json`, the marker
  and the directory all still present.
* `plan.txt` replaced by a FIFO -> `ABORT: ... contains plan.txt, which is not a
  regular file; leaving everything in place`; the FIFO, `xray`, `client.json`, the
  marker and the directory all still present.

The positive path is unchanged and re-verified in the same run: the stand-in
process with the exact identity is terminated, no other process is signalled and
the correct directory is removed. Result of the full run: 45 PASS, 0 FAIL,
0 SKIP (the `mkfifo` case reports SKIP if the utility were missing; it is present
on the build host, so it ran). `sh -n` passes on both scripts, and no
`/tmp/task78-*` directory or `xray` process remained afterwards. `main` was not
modified, stage 2 was not executed and the router was not contacted.

## 11. Stage 2A — preflight for the router test (mirrored networking)

Stage 2A is a read-only preflight. It contacts no router session, starts no process
on the device, copies nothing to the device and changes no setting on Windows, in
WSL2 or on the router. The owner enabled Mirrored Networking in WSL2 before this
stage; everything below was measured in that configuration, which was never
changed during the preflight.

Status of this stage:

| Level | Result | Evidence |
|---|---|---|
| `Host-verified` | YES | all measurements and transfers below ran on the build host (Windows 11 + WSL2 Ubuntu 24.04) |
| `Network-path-verified` | **PARTIAL** | WSL2 → router verified (ICMP, TCP 22/80/443). Router → WSL2 (TCP and UDP) **not** verified: it needs a connection *from* the device, which Stage 2A must not make |
| `Router-verified` | **NO** | the ARM64 binary has still never been executed on the device |

### 11.1. Windows and WSL2 network state

Read-only observations. Nothing was reconfigured.

| Item | Observed value |
|---|---|
| `%USERPROFILE%\.wslconfig` | `[wsl2]`, `swap=0`, `networkingMode=mirrored` |
| WSL distribution | `Ubuntu-24.04`, version 2, kernel `6.18.58.1-microsoft-standard-WSL2`, `systemd=true` |
| WSL interfaces | `lo 127.0.0.1/8`, `lo 10.255.255.254/32`, `eth0 172.19.0.1/30`, `eth2 192.168.1.132/24` |
| Mirrored confirmation | `eth2` carries the **same** address as the Windows Wi-Fi adapter (`192.168.1.132/24`), and `eth0` mirrors the Happ tunnel adapter (`172.19.0.1/30`, `happ-xray`, `172.19.0.3/32`) |
| WSL routing table | `default dev eth0 metric 1` (Happ tunnel), `default via 192.168.1.1 dev eth2 metric 50`, `192.168.1.0/24 dev eth2 metric 306` |
| Windows adapters | Wi-Fi `192.168.1.132/24` (DHCP), `happ-xray 172.19.0.1/30`, `Ethernet` disconnected, two `169.254.x` host vNICs |
| Windows default routes | `happ-xray` and Wi-Fi, both metric 0 |
| Router reachability from WSL2 | `ping 192.168.1.1` 2/2 replies, 1.62–1.69 ms; `ip neigh` shows `192.168.1.1 dev eth2 lladdr a4:ba:70:48:d3:74 REACHABLE` |
| Router TCP from WSL2 | `192.168.1.1` ports 22, 80, 443 open |
| Windows Firewall | Domain/Private/Public all `Enabled=True`; inbound/outbound defaults `NotConfigured` (unchanged) |
| Hyper-V firewall (WSL VM) | `Enabled=True`, `DefaultInboundAction=Block`, `DefaultOutboundAction=Allow`; the only allow rules that apply are the WSL core ICMPv4/ICMPv6/mDNS rules |
| Happ state | `Happ.exe` (pid 11904), `happd` (pid 3880) and Happ's own `xray.exe` (pid 7048) listening on `127.0.0.1:10808`, `:10809`, `:11111`. Not touched; its version and Kill Switch state remain unestablished |
| WSL resources | 4 vCPU, `MemAvailable 7473396 kB`, 949 GiB free on `/`; userspace tools: `python3`, `curl`, `nc`, `openssl`, `ss`, `sha256sum`, `od` present; `socat`, `tcpdump`, `iperf3`, `jq` absent |

Two consequences matter for Stage 2:

1. **Mirrored networking shares the port space with Windows.** Binding `127.0.0.1:10808`
   in WSL2 fails with `EADDRINUSE` because Happ's `xray.exe` already holds that port
   on Windows. The mandatory scenarios use client SOCKS ports `10801`–`10807`, which
   are free, but the configuration-only scenarios `shadowsocks` (10808) and `socks`
   (10809) cannot be started in WSL2 while Happ is running. This does not affect any
   mandatory test and no port was changed.
2. **WSL2's default route goes through the Happ tunnel** (`eth0`, metric 1). LAN
   traffic is not affected because `192.168.1.0/24` is routed through `eth2`, but any
   test step that needed the internet would leave through Happ's tunnel.

### 11.2. Inbound reachability of a WSL2 listener

Measured twice, with a temporary listener started by this task, identified by PID and
stopped by PID afterwards; no port was left open and no service was installed.

| Probe | Listener | From WSL2 itself | From Windows |
|---|---|---|---|
| `python3 -m http.server 18443 --bind 192.168.1.132` | `192.168.1.132:18443` | not probed | connection failed |
| `python3 -m http.server 18444 --bind 127.0.0.1` | `127.0.0.1:18444` | `HTTP 200` | connection failed to `127.0.0.1:18444` **and** to `192.168.1.132:18444` |

A loopback listener works inside WSL2 and is unreachable from Windows, and the
mirrored loopback namespace is otherwise shared (see the `EADDRINUSE` observation
in 11.1). The only mechanism that matches both observations is the Hyper-V firewall
for the WSL VM with `DefaultInboundAction=Block` and no allow rule for these ports.

Therefore the router → WSL2 direction is expected to be **blocked by default**, and
the path is not marked verified. Verifying it requires a connection initiated from
the device (Stage 2B plus an authorised firewall rule) — see 11.7.

### 11.3. Artifacts and test infrastructure

| Check | Result |
|---|---|
| ARM64 binary | `~/work/task78-work/build/openwrt-arm64/xray`, 30015648 B, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` — matches `manifest.json` |
| AMD64 binary | `~/work/task78-work/build/wsl2-amd64/xray`, 32260256 B, SHA-256 `a16afe3ab9d10bb06c06f4a7a7d4747d65e60c8ea367971ac0dda7a7df000771` — matches `manifest.json` |
| AMD64 runnable in WSL2 | `xray version` → `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/amd64)` |
| Test ports | `18443`–`18454`, `10801`–`10807`, `18085`, `19090`, `19091` free in WSL2 and on Windows (the only Windows listeners in the range are Happ's `10808`/`10809`/`11111`, outside the mandatory set) |
| Local API | `observatory.json` keeps `api.listen` on `127.0.0.1:18085` |
| Wildcard listeners | none in any rendered config |
| Process control | `prepare.sh`/`cleanup.sh` unchanged: PID identity by executable path, command line and start time; exact-name removal with `rmdir` |
| Scenario coverage | `matrix.json` still declares the 7 mandatory scenarios (TCP: VLESS+REALITY+XHTTP, VLESS+REALITY+RAW/Vision, VLESS+TLS+XHTTP, VLESS+gRPC+TLS, VMess+WS+TLS, Trojan+TLS; UDP: Hysteria 2) |

### 11.4. Two blocking defects found in the Stage-2 test material

**1. A rendered config could not use the WSL2 LAN address.** Every template hard-coded
`"listen": "127.0.0.1"` and every client outbound dialled `127.0.0.1`, so the server
could only be reached from the same host and a client copied to the router would dial
itself. Stage 1 never needed otherwise; Stage 2B cannot start without it.

Fix: the templates now carry `{{BIND}}` (server-role inbound) and `{{SERVER_ADDR}}`
(client-role outbound destination), and `render-configs.py` gained three options:

```text
--bind ADDR           server-role inbound address (default 127.0.0.1)
--server-addr ADDR    address client-role outbounds dial (default 127.0.0.1)
--inline-client-certs embed the test certificate in client configs
```

With no option the output is byte-identical to Stage 1. `--bind` values pass
`validate_address`, which refuses `0.0.0.0`, broadcast, multicast, reserved and
non-IPv4 addresses, so a rendered config can never listen on every interface. The
client SOCKS inbound stays `127.0.0.1` and the observatory API stays on loopback.

**2. A client config could not be copied to the device.** The TLS client configs
referenced the generated certificate by path (`certificateFile`), which exists only
on the build host. Copying the certificate next to the config would also break
`cleanup.sh`, whose four-name contract would refuse the extra file, and
`prepare.sh` copies exactly one config.

Fix: `--inline-client-certs` embeds the certificate (`certificate` instead of
`certificateFile`), so a Stage-2 client config is self-contained and the prepared
directory keeps its four known files. Certificate verification stays enabled — no
config uses `allowInsecure`.

Supporting files: `router-tier2/plan-template.txt` was added because `prepare.sh`
requires a plan file with `APPROVED-BY-OWNER:`, `TOKEN:`, `BIND: 127.0.0.1` and
`ROLLBACK:`, and the repository had no such template. `BIND` describes the
*router-side client* inbound only; the server-side bind is the WSL2 LAN address and
is deliberately outside `prepare.sh`'s scope, which the template and the
`router-tier2` README now state.

### 11.5. Verification performed in this stage

All commands ran in WSL2 Ubuntu 24.04 against the files of this branch.

| Check | Command | Result |
|---|---|---|
| Stage-2 render | `render-configs.py --bind 192.168.1.132 --server-addr 192.168.1.132 --inline-client-certs` | 23 configs; 11 server inbounds on `192.168.1.132`, the API on `127.0.0.1:18085`, no `0.0.0.0` anywhere, 10 client outbounds dial `192.168.1.132`, no `certificateFile` left in client configs |
| Stage-2 config validity | `verify-configs.sh` on the LAN-bound set | 23 PASS, 0 FAIL, 0 SKIP, exit 0 |
| Stage-1 regression | default render + `verify-configs.sh` + `host-tests.sh` | 23/23 configs accepted; 7/7 mandatory scenarios, 3 runs each, 4 MiB payload, checksum match, all listeners released, exit 0 |
| LAN-bound real transfer | server bound to `192.168.1.132`, client dialling `192.168.1.132`, SOCKS on loopback | `trojan-tls`: listener `192.168.1.132:18448`, `HTTP 200`, 1048576 B, checksum match. `hysteria2`: `192.168.1.132:18449` UDP, `HTTP 200`, checksum match. No listener remained |
| Stage-2 helper self-test | `router-tier2/selftest.sh` | 45 PASS, 0 FAIL, 0 SKIP |
| Residue | process and directory check | no `xray`/`python3` process, no `/tmp/task78-*` directory |

What the LAN-bound transfer does **not** prove: that another host can reach
`192.168.1.132:18448`. It proves the configuration path (bind address, dial address,
inline certificate, checksum) works end to end, which is the part the host can test.

### 11.6. Decisions the owner must make before Stage 2B

**Superseded by 12.4 and 12.7.** Kept as the record of the previous run.

1. **Inbound firewall rule (blocking).** With `DefaultInboundAction=Block` for the
   WSL VM, the router cannot reach the WSL2 server, so Stage 2B cannot start. Two
   options:
   * **A — scoped Hyper-V firewall rule (recommended).** A rule limited to the
     router's address and the exact test ports, removed after the run. Exact
     commands, requiring an elevated prompt, in 11.7 Phase 1. This is a Windows
     change and was **not** made.
   * **B — reverse the roles and change nothing on Windows.** The ARM64 binary runs
     as the *server* on the router (`192.168.1.1:18443`), the AMD64 client runs in
     WSL2 and dials it — the direction already proven open. Data integrity is
     checked in WSL2. Limits: it exercises the server role, not the client role the
     product will use; it needs `prepare.sh`/`cleanup.sh` extended with a role option
     (small change, not written yet); and the router needs a local HTTP target
     (`busybox httpd` is part of the base image, no package install).
2. **Router-side fetcher.** The data path needs a SOCKS-capable client on the device.
   `curl` is not part of the base OpenWrt image, and Stage 2A may not check. If the
   read-only preflight of Stage 2B finds no `curl`, the payload check becomes SKIP and
   needs either the owner's approval to install a package on the router or option B.
3. **Happ.** Its Kill Switch state is still unknown and was not touched. The LAN path
   does not depend on it, but if the preflight of Stage 2B shows the first data check
   failing only while Happ is connected, the owner decides whether Happ is paused for
   the run.

### 11.7. Stage 2B plan (not executed, awaiting approval)

> **Superseded** by 12.7, 13.5 and 14.1–14.3. Kept as history: its `ss` listener
> checks, its `nohup` launches and its `$WORK/logs/pids` cleanup are not part of the
> current plan.

**Superseded by 12.7.** Kept as the record of the previous run.

The plan covers all 7 mandatory scenarios. Per scenario: server port, client SOCKS
port, transport (`matrix.json`), server bound to `192.168.1.132`, client SOCKS bound
to `127.0.0.1`, 4 MiB payload, SHA-256 comparison, 3 repetitions, bounded run time.

| # | Scenario | Server port / transport | Client SOCKS |
|---|---|---|---|
| 1 | VLESS + REALITY + XHTTP | 18443 / TCP | 10801 |
| 2 | VLESS + REALITY + RAW/TCP + Vision | 18444 / TCP | 10802 |
| 3 | VLESS + TLS + XHTTP | 18445 / TCP | 10803 |
| 4 | VLESS + gRPC + TLS | 18446 / TCP | 10804 |
| 5 | VMess + WebSocket + TLS | 18447 / TCP | 10805 |
| 6 | Trojan + TLS | 18448 / TCP | 10806 |
| 7 | Hysteria 2 | 18449 / UDP | 10807 |

**Phase 0 — read-only preflight on the device** (owner-approved session, `ssh
root@192.168.1.1`, no change):

```sh
uname -m                                   # require aarch64
. /etc/openwrt_release; echo "$DISTRIB_RELEASE $DISTRIB_REVISION"   # require 25.12.6 r33311
df -Pk /tmp | awk 'NR==2 {print $4}'       # require >= 32768
awk '/^MemAvailable:/ {print $2}' /proc/meminfo                     # require >= 65536
for p in /proc/[0-9]*; do [ "$(cat $p/comm 2>/dev/null)" = xray ] && echo "xray running: $p"; done
command -v curl; command -v wget; command -v uclient-fetch; command -v nc
command -v sha256sum; command -v jsonfilter; command -v python3
ss -lntu | grep -E ':(18443|18444|18445|18446|18447|18448|18449|10801|10802|10803|10804|10805|10806|10807)\b'
```

Stop immediately if: architecture is not `aarch64`; the release differs from
`25.12.6 r33311`; `/tmp` free space is below 32768 kB; `MemAvailable` is below
65536 kB; any process named `xray` runs (it is not touched and not stopped); any
test port is in use; `sha256sum` is missing. Record which fetchers exist — this
decides between the full and the reduced data check (11.6, item 2).

**Phase 1 — owner-authorised firewall scope (only if option A is chosen).** Elevated
PowerShell on Windows, exact addresses and ports, nothing broader:

```powershell
New-NetFirewallHyperVRule -Name 'task78-stage2-tcp' -DisplayName 'Task78 stage 2 inbound TCP (router only)' `
  -Direction Inbound -Action Allow -Protocol TCP -LocalPorts 18443-18449 -RemoteAddresses 192.168.1.1
New-NetFirewallHyperVRule -Name 'task78-stage2-udp' -DisplayName 'Task78 stage 2 inbound UDP (router only)' `
  -Direction Inbound -Action Allow -Protocol UDP -LocalPorts 18449 -RemoteAddresses 192.168.1.1
Get-NetFirewallHyperVRule | Where-Object Name -like 'task78-*'     # verify scope before the run
```

Rollback, executed in Phase 6 even after a failed run:

```powershell
Remove-NetFirewallHyperVRule -Name 'task78-stage2-tcp','task78-stage2-udp'
Get-NetFirewallHyperVRule | Where-Object Name -like 'task78-*'     # must be empty
```

**Phase 2 — server side in WSL2** (`~/work/task78-stage2a`, per scenario):

```sh
render-configs.py --work-dir ~/work/task78-stage2a --xray ~/work/task78-work/build/wsl2-amd64/xray \
  --templates tools/xray/configs --bind 192.168.1.132 --server-addr 192.168.1.132 --inline-client-certs
WORK_DIR=~/work/task78-stage2a sh tools/xray/verify-configs.sh          # 23/23 required
cd ~/work/task78-stage2a/tests && python3 -m http.server 19090 --bind 127.0.0.1 &   # payload + /health
python3 tools/xray/testdata/tls-masquerade.py 19091 secrets/tls-cert.pem secrets/tls-key.pem &
~/work/task78-work/build/wsl2-amd64/xray run -c ~/work/task78-stage2a/configs/server/<scenario>.json &
ss -lntup | grep -E ':(1844[0-9]|19090|19091)\b'      # only 192.168.1.132:<port> and 127.0.0.1 helpers
```

Every started process gets its PID written to a file; identity is re-checked before
any signal (`/proc/<pid>/exe` = the built binary, command line = `run -c <path>`).
Server lifetime per scenario: at most 180 s, then stopped by PID.

**Phase 3 — client on the device** (option A only):

```sh
scp -O ~/work/task78-work/build/openwrt-arm64/xray root@192.168.1.1:/tmp/xray.task78
sha256sum /tmp/xray.task78        # require 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
scp -O ~/work/task78-stage2a/configs/client/<scenario>.json root@192.168.1.1:/tmp/client.json
scp -O tools/xray/router-tier2/prepare.sh tools/xray/router-tier2/cleanup.sh \
  tools/xray/router-tier2/plan-template.txt root@192.168.1.1:/tmp/
# on the device: fill plan.txt from plan-template.txt (token, rollback, approval line)
sh /tmp/prepare.sh --token <token> --plan /tmp/plan.txt --config /tmp/client.json --binary /tmp/xray.task78
cd /tmp/task78-<token> && ./xray run -c client.json &   # record the PID
ss -lnt | grep ':1080[1-7]'                             # require 127.0.0.1 only
curl --socks5-hostname 127.0.0.1:<socks> -o /tmp/task78dl-<token>.bin \
  -w '%{http_code} %{size_download} %{time_connect} %{time_total} %{speed_download}' \
  --max-time 30 http://127.0.0.1:19090/payload.bin
sha256sum /tmp/task78dl-<token>.bin                     # must equal the payload SHA-256
```

Deliberate detail: the download goes to `/tmp/task78dl-<token>.bin`, **outside** the
test directory, because `cleanup.sh` removes only the four names `prepare.sh`
created; a fifth file inside it would (correctly) abort the cleanup. The same applies
to the staged files `/tmp/xray.task78`, `/tmp/client.json`, `/tmp/plan.txt`,
`/tmp/prepare.sh`, `/tmp/cleanup.sh`, which are removed with `rm -f` on those exact
paths after `prepare.sh` has copied what it needs.

If `curl` is absent, Phase 3 stops after the SOCKS listener check, the reduced check
is recorded as SKIP with the client and server logs, and the owner decides (11.6).

**Phase 4 — measurements** (per scenario, 3 repetitions):

```sh
cat /proc/loadavg; free -m; awk '/^MemAvailable:/ {print $2}' /proc/meminfo   # before
awk '/^cpu / {print}' /proc/stat                                             # twice, during
cat /proc/<pid>/status | grep -E 'VmRSS|Threads'                             # client on the router
```

Recorded: connection time (`time_connect`), total time, throughput, checksum match,
client and server errors, and the same CPU/RAM readings after the stop. No
performance conclusion is drawn before these numbers exist.

**Phase 5 — cleanup after every scenario and after any interruption:**

```sh
sh /tmp/cleanup.sh <token>                 # identity-checked stop + exact-name removal
ls -d /tmp/task78-<token>                  # must not exist
rm -f /tmp/task78dl-<token>.bin /tmp/xray.task78 /tmp/client.json /tmp/plan.txt /tmp/prepare.sh /tmp/cleanup.sh
ss -lntu | grep -E ':(1844[0-9]|1080[1-7]|19090|19091)\b'   # must be empty
```

On the build host the same check for processes (`/proc/<pid>/exe`), listeners and
`/tmp/task78-*` runs before the next scenario starts.

**Phase 6 — teardown:** firewall rules removed and verified (11.7 Phase 1 rollback),
no `xray` process on either side, no test listener, no `/tmp/task78-*`, no test file
left under `/tmp`, and the router's configuration unchanged (`uci show` is not
modified; no service restarted).

**Immediate stop conditions:** SHA-256 or architecture mismatch; a listener on a
wildcard or unexpected address; an existing `xray` process on the device; resources
below the thresholds; the first failed data check in a scenario (the scenario stops,
artifacts are kept for analysis); any error that would require changing router
configuration, DNS, firewall or routing.

### 11.8. What remains unverified

* Router → WSL2 TCP and UDP reachability (needs the device and, most likely, the
  rule in 11.6).
* Real QUIC/Hysteria 2 exchange with the device as the client.
* Execution of the ARM64 binary on the device — `Router-verified` stays **NO**.
* Router CPU/RAM/throughput during a tunnel — no measurement exists yet.
* Happ version, Kill Switch state and its effect on the LAN path.
* Whether the mirrored stack keeps the LAN address stable across a WSL restart
  (today `192.168.1.132/24`, taken from the Windows Wi-Fi adapter by DHCP).
## 12. Stage 2A revision 2 — inbound allowed, router → WSL2 verified, audit corrections

This section supersedes the firewall conclusion of 11.2, the decision list of 11.6 and
the plan of 11.7. Sections 11.1–11.8 stay in place as the record of the previous run
and are not rewritten; where they conflict with this section, this section applies.

Between the two runs the owner changed exactly one thing: a global inbound allow for
the WSL VM in the Hyper-V firewall. This revision changed nothing on Windows, in WSL2,
on the router or in Happ; it verified the new state and repeated the measurements.

| Level | Result | Evidence |
|---|---|---|
| `Host-verified` | YES | every command ran on the build host (Windows 11 24H2 26100.9711 + WSL2 Ubuntu 24.04) |
| `Network-path-verified` | **YES (probe only)** | the router reached a WSL2 TCP listener (1 MiB, SHA-256 match) and completed a UDP request/response (3/3) |
| `Router-verified` | **NO** | no Xray process has ever run on the device; a probe is not a tunnel |

A successful probe proves reachability of one port in one direction. It does not prove
Xray, a transport, a routing policy or a VPN tunnel on the device.

### 12.1 Hyper-V firewall state as measured

Read-only. `Get-NetFirewallHyperVProfile -Name '{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}'`:

| Parameter | Domain | Private | Public |
|---|---|---|---|
| `Enabled` | `NotConfigured` | `NotConfigured` | `NotConfigured` |
| `DefaultInboundAction` | **`Allow`** | **`Allow`** | **`Allow`** |
| `DefaultOutboundAction` | `NotConfigured` | `NotConfigured` | `NotConfigured` |
| `AllowLocalFirewallRules` | `NotConfigured` | `NotConfigured` | `NotConfigured` |

* The Creator ID is the WSL one and the only VM creator on the machine:
  `Get-NetFirewallHyperVVMCreator` returns a single row,
  `{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}` → `WSL`, so the value cannot belong to a
  different virtual machine.
* `LoopbackEnabled` and `AllowHostPolicyMerge` do not exist on this build: the
  `MSFT_NetFirewallHyperVProfile` object exposes only `VMCreatorId`, `Profile`,
  `Enabled`, `DefaultInboundAction`, `DefaultOutboundAction` and
  `AllowLocalFirewallRules`, and `Set-NetFirewallHyperVProfile` has no matching
  parameters. They are recorded as **not readable on this build**, not as "unset".
* No `task78-*` Hyper-V rule exists. The scoped-rule proposal in 11.6/11.7 Phase 1 is
  **void** and must not be created.
* Windows Firewall is unchanged: Domain/Private/Public all `Enabled=True`, inbound and
  outbound defaults `NotConfigured`.
* The only WSL-specific inbound rules are the stock `WslCore` ICMPv4, ICMPv6 and mDNS
  allow rules, plus the `HostFirewallLocal` policy the host already carried.

### 12.2 WSL2 identity at the time of the tests

| Item | Value |
|---|---|
| LAN address | `eth2 192.168.1.132/24` (same as the Windows Wi-Fi adapter, mirrored) |
| Other addresses | `eth0 172.19.0.1/30` (Happ tunnel), `lo 10.255.255.254/32` |
| Routes | `default dev eth0 metric 1`, `default via 192.168.1.1 dev eth2 metric 50`, `192.168.1.0/24 dev eth2 metric 306` |
| `resolv.conf` | `nameserver 10.255.255.254` (WSL's own DNS proxy) |
| Router reachable | `ping 192.168.1.1` 2/2, 2.07–2.70 ms |

The address is taken from the Windows Wi-Fi adapter by DHCP, so it is **not** a
constant. Every Stage-2B command must read it at run time
(`ip -4 -o addr show eth2 | awk '{print $4}'`), and the plan must not hard-code it.

### 12.3 Reachability probes

Both probes were served by a temporary listener started by this task, bound to the
single address `192.168.1.132` (never `0.0.0.0`), verified with `ss`, and stopped by
PID afterwards.

#### 12.3.1 TCP, port 18451

Server: `python3` HTTP listener on `192.168.1.132:18451`, 1 MiB random payload,
SHA-256 `68f84a47d0d911d97a6dc007c63927d0767395cee0a8c326dac03ff5b88f91d0`.

| Direction | Result |
|---|---|
| WSL2 → its own LAN address | `HTTP 200`, 1048576 B, connect 0.16 ms, SHA-256 match |
| **Router `192.168.1.1` → WSL2** | **`HTTP 200`, 1048576 B, connect 3.9 ms, total 0.82 s, ≈1.28 MB/s, SHA-256 match** |
| Windows → WSL2 | `curl` timed out after 20 s (exit 28), `Test-NetConnection` `False` |

Server-side log, which proves the peer and the request:

```text
LISTEN sockname=192.168.1.132:18451 payload=1048576 bytes sha256=68f84a47...f91d0
REQ peer=192.168.1.132:46094 path=/payload.bin sent=1048576 bytes
REQ peer=192.168.1.132:46100 path=/sha sent=64 bytes
REQ peer=192.168.1.1:54990 path=/payload.bin sent=1048576 bytes
```

The third line is the device. The listener address as seen by `ss` was
`192.168.1.132:18451` only; the wildcard check was empty.

The Windows → WSL2 direction still fails while the router succeeds. That is an
observation, not an explanation: the same WSL2 listener answers its own LAN address
and the device, but not the Windows host. The most plausible cause is the mirrored
host ↔ guest loopback path (`hostAddressLoopback`, off in this `.wslconfig`), which is
a Windows/WSL setting this task may not change. It does not affect Stage 2B, where
every connection starts on the device.

#### 12.3.2 UDP, port 18453 — verified request/response

The device has no UDP echo client, so the exchange was made with the device's own DNS
client and a one-answer DNS responder: the query name is the unique payload and the
returned TXT record is the expected answer. Both sides log the exchange.

Responder bound to `192.168.1.132:18453`, rendering `TXT "task78-udp-ok-7f3ac1"`.

| Query | Answer received on the device | Query time |
|---|---|---|
| `t78udp-a7f3c1.task78.test` | `"task78-udp-ok-7f3ac1"` | 60 ms (`real`) |
| `t78udp-b918d2.task78.test` | `"task78-udp-ok-7f3ac1"`, `status: NOERROR`, `ANSWER SECTION` | **10 ms** |
| `t78udp-cc33e7.task78.test` | `"task78-udp-ok-7f3ac1"` | — |

Responder log:

```text
UDP LISTEN sockname=192.168.1.132:18453 txt=task78-udp-ok-7f3ac1
RECV peer=192.168.1.1:55442 qname=t78udp-a7f3c1.task78.test qtype=16 bytes=66 answered=76 bytes
RECV peer=192.168.1.1:42072 qname=t78udp-b918d2.task78.test qtype=16 bytes=66 answered=76 bytes
RECV peer=192.168.1.1:56140 qname=t78udp-cc33e7.task78.test qtype=16 bytes=66 answered=76 bytes
```

3 of 3 queries arrived from `192.168.1.1` carrying the exact unique names, and each was
answered; the device printed the expected TXT value. UDP inbound from the device is
therefore verified for one port, and the lifetime of the answers to the listener's own
log confirms the traffic was not merely sent.

#### 12.3.3 The port-53 observation, stated as an open question

The first attempt used port 53, because it needed no privileged binding on the device
side: the responder ran on `192.168.1.132:53` and the device queried it with both
`dig -p 53` and busybox `nslookup`. Both timed out and **no packet reached the
responder**. Repeating the identical exchange on port 18453 succeeded immediately
(12.3.2), and the device's ruleset gives no explanation: `nft list ruleset` (157 lines)
contains no rule for destination port 53 and `uci show firewall` contains no DNS
redirect.

* Observation: UDP to `192.168.1.132:53` from the device does not arrive; UDP to
  `192.168.1.132:18453` does.
* Hypothesis (not confirmed, not acted on): WSL's DNS tunnelling intercepts port-53
  traffic before it reaches a guest socket — `resolv.conf` points at the WSL DNS proxy
  `10.255.255.254`, and `.wslconfig` does not disable tunnelling.
* Consequence: none for Stage 2B. No scenario uses port 53; Hysteria 2 uses
  `18449/UDP`.

### 12.4 Audit corrections

**(a) TLS masquerade paths.** The previous plan started the masquerade helper from the
tools directory with relative `secrets/...` paths, which resolve against the caller's
working directory, not the work directory where `render-configs.py` writes the
certificate. `render-configs.py` puts the key pair in `<work-dir>/secrets/`. Every
Stage-2B command now names an explicit working directory and absolute paths:

```sh
WORK=/home/user/work/task78-stage2a
REPO=/home/user/work/vpn-manager-openwrt
mkdir -p "$WORK/logs"
cd "$WORK" || exit 1
nohup python3 "$REPO/tools/xray/testdata/tls-masquerade.py" 19091 \
  "$WORK/secrets/tls-cert.pem" "$WORK/secrets/tls-key.pem" \
  >"$WORK/logs/masquerade.log" 2>&1 &
echo "masquerade $!" >>"$WORK/logs/pids"
```

The payload server is independent of the caller's directory as well, via
`--directory`:

```sh
nohup python3 -m http.server 19090 --bind 127.0.0.1 --directory "$WORK/tests/serve" \
  >"$WORK/logs/http.log" 2>&1 &
echo "http $!" >>"$WORK/logs/pids"
```

`tls-masquerade.py` binds `127.0.0.1` only; that is correct for the REALITY
destination, which is dialled by the server process on the same host.

**(b) `/tmp/plan.txt`.** `prepare.sh` takes the plan with `--plan`, but the previous
plan never created that file. It is generated on the device from the committed
template, which keeps a single source for its structure. Tested in WSL against
`tools/xray/router-tier2/plan-template.txt`; all four checks `prepare.sh` performs pass:

```sh
TOKEN=task78a
sed -e "s/^TOKEN: .*/TOKEN: $TOKEN/" \
    -e "s|^ROLLBACK: .*|ROLLBACK: sh /tmp/cleanup.sh $TOKEN|" \
    -e "s|^APPROVED-BY-OWNER: .*|APPROVED-BY-OWNER: owner approval <date>, <message or commit>|" \
    -e "s/^SERVER_ADDR: .*/SERVER_ADDR: <WSL2 LAN IPv4>/" \
    -e "s|^SERVER_CONFIG: .*|SERVER_CONFIG: <rendered server config path>|" \
    -e "s/^TEST_PORT: .*/TEST_PORT: <server port>/" \
    -e "s/^CLIENT_SOCKS_PORT: .*/CLIENT_SOCKS_PORT: <socks port>/" \
    -e "s/^TRANSPORT: .*/TRANSPORT: <tcp or udp>/" \
    -e "s/^BINARY_SHA256: .*/BINARY_SHA256: <sha256 from manifest.json>/" \
    -e "s/^MAX_RUNTIME_SECONDS: .*/MAX_RUNTIME_SECONDS: 180/" \
    -e "s|^STOP_CONDITION: .*|STOP_CONDITION: <abort condition>|" \
    -e "s|^CLEANUP: .*|CLEANUP: sh /tmp/cleanup.sh $TOKEN; rm -f /tmp/task78dl-$TOKEN.bin|" \
    /tmp/plan-template.txt >/tmp/plan.txt
grep -q '^APPROVED-BY-OWNER:[[:space:]]*[^[:space:]]' /tmp/plan.txt &&
grep -q "^TOKEN:[[:space:]]*$TOKEN\$" /tmp/plan.txt &&
grep -q '^BIND:[[:space:]]*127\.0\.0\.1$' /tmp/plan.txt &&
grep -qi '^ROLLBACK:[[:space:]]*[^[:space:]]' /tmp/plan.txt && echo "plan checks: PASS"
```

The `BIND: 127.0.0.1` line is already concrete in the template and must not be edited:
it describes the router-side client inbound only.

**(c) Diagnostic wording.** 11.2 concluded that the failed Windows → WSL2 connections
were caused by the Hyper-V inbound default. That was a hypothesis presented as a cause.
The corrected split is:

| Kind | Content |
|---|---|
| Observation | WSL2 answered its own LAN address; Windows did not reach either a LAN-bound or a loopback-bound WSL2 listener |
| Verified setting | at that time `DefaultInboundAction=Block` with no allow rule for those ports |
| Verified test | after the owner's change, the device reached `192.168.1.132:18451` (TCP) and `192.168.1.132:18453` (UDP); Windows still cannot |
| Hypothesis | the earlier Windows failures were the inbound default; the remaining Windows failure is the mirrored host ↔ guest loopback |

Because Windows still fails, no single mechanism is claimed to explain both directions.

### 12.5 Third defect found on the device: `od` is missing

While checking which tools the device actually has, `od` turned out to be absent from
the OpenWrt 25.12.6 base image: it is not in `/bin`, `/sbin`, `/usr/bin` or
`/usr/sbin`, and `od: applet not found` / `ash: od: not found`. `prepare.sh` read the
ELF header with `od`, so on this device it would have failed at the first check with
"is not an ELF file" — every Stage-2B run would have stopped there.

`hexdump` is present and produces the same bytes:

```text
hexdump -s 0  -n 4 -e '1/1 "%02x"' /bin/busybox  ->  7f454c46
hexdump -s 4  -n 2 -e '1/1 "%02x"' /bin/busybox  ->  0201
hexdump -s 18 -n 2 -e '1/1 "%02x"' /bin/busybox  ->  b700
```

`prepare.sh` now prefers `hexdump`, keeps `od` as the fallback, and fails with an
explicit message when neither exists. The behaviour for a wrong-architecture binary is
unchanged and is still covered by the helper self-test.

### 12.6 Verification runs in this revision

| Check | Command | Result |
|---|---|---|
| Stage-1 render | `render-configs.py --work-dir … --xray <amd64>` (no address options) | 23 configs, 11 server inbounds `127.0.0.1`, API `127.0.0.1:18085`, no `0.0.0.0` |
| Stage-1 config tests | `verify-configs.sh` on that set | 23 PASS, 0 FAIL, 0 SKIP, exit 0 |
| Host-to-host | `host-tests.sh`, 7 scenarios × 3 runs, 4 MiB (4194304 B) | 7/7 scenarios PASS, `sha_match=yes`, HTTP 200 in every run, no listener left |
| Stage-2 helper self-test | `router-tier2/selftest.sh` | **45 PASS, 0 FAIL, 0 SKIP** (the AMD64 rejection case now goes through the `hexdump` reader) |
| `plan.txt` generation | `sed` from the template + the four `prepare.sh` checks | generation and checks PASS |
| Residue | `ss`, `ls -d /tmp/task78-*`, `pgrep -f 'xray run'` | no test listener, no test directory, no `xray` process |

### 12.7 Stage 2B plan, revision 2 (not executed)

> **Superseded** by 13.5 as amended in 14.1–14.3. Kept as history: this revision still
> used `ss` on the device, `nohup` for the WSL2 helpers and a `pids` file whose PIDs
> were killed after a re-check that was never implemented. The current plan uses
> `netstat` on the device, `setsid` + `timeout -s TERM 180` for the client and
> systemd transient units for the WSL2 side (15.4).

**Superseded by 13.5.** Kept as the record of the previous revision; the plan
that applies is 13.5.

Supersedes 11.7. Differences: no firewall phase, an actual tool inventory, the WSL2
address read at run time, absolute paths for the helpers, an explicit `plan.txt` step,
and the measured reachability result.

Device inventory measured read-only in this revision:

| Tool | Present | Consequence |
|---|---|---|
| `curl` | `/usr/bin/curl` | the full data check is possible; 11.6 item 2 is resolved |
| `dig` | `/usr/bin/dig` | the device does have a UDP client for a non-53 port |
| `nc` | busybox, `nc [IPADDR PORT]` only | no `-u`, no `-l`: it cannot serve as a UDP client or a listener |
| `jsonfilter` | `/usr/bin/jsonfilter` | `prepare.sh` can inspect the client config without `python3` |
| `sha256sum` | `/usr/bin/sha256sum` | payload and binary checks are possible |
| `hexdump` | `/usr/bin/hexdump` | ELF header check works (12.5) |
| `od`, `python3`, `tftp`, `openssl` | absent | not used by any step |
| `df`, `awk`, `wc`, `stat` | present | `prepare.sh` resource and mode checks work |

Scenarios and ports are unchanged from 11.7: 18443/10801, 18444/10802, 18445/10803,
18446/10804, 18447/10805, 18448/10806 (TCP), 18449/10807 (UDP/QUIC).

**Phase 0 — read-only preflight on the device** (unchanged conditions): architecture
`aarch64`, release `25.12.6 r33311`, `/tmp` free ≥ 32768 kB, `MemAvailable` ≥ 65536 kB,
no process named `xray`, no test port in use, `curl`, `sha256sum`, `jsonfilter`,
`hexdump` present. Read the WSL2 address in the same session:

```sh
wsl.exe -d Ubuntu-24.04 -- bash -lc 'ip -4 -o addr show eth2 | awk "{print \$4}"'
```

**Phase 1 — firewall.** None. The owner's global inbound allow stays exactly as
measured in 12.1; no rule is created, and therefore none has to be removed.

**Phase 2 — server side in WSL2**, per scenario, with absolute paths:

```sh
WORK=/home/user/work/task78-stage2a
REPO=/home/user/work/vpn-manager-openwrt
python3 "$REPO/tools/xray/render-configs.py" --work-dir "$WORK" \
  --xray /home/user/work/task78-work/build/wsl2-amd64/xray \
  --templates "$REPO/tools/xray/configs" \
  --bind <WSL2 LAN IPv4> --server-addr <WSL2 LAN IPv4> --inline-client-certs
XRAY=/home/user/work/task78-work/build/wsl2-amd64/xray WORK_DIR="$WORK" \
  sh "$REPO/tools/xray/verify-configs.sh"                    # 23/23 required
# payload server and REALITY destination exactly as in 12.4 (a)
nohup /home/user/work/task78-work/build/wsl2-amd64/xray run -c "$WORK/configs/server/<scenario>.json" \
  >"$WORK/logs/server-<scenario>.log" 2>&1 &
echo "server $!" >>"$WORK/logs/pids"
ss -lntup | grep -E ':(1844[0-9]|19090|19091)\b'   # only <LAN IPv4>:<port> and 127.0.0.1 helpers
```

**Phase 3 — client on the device.** Stage the binary, the client config and the two
helpers, verify the binary SHA-256, generate `/tmp/plan.txt` as in 12.4 (b), prepare,
start the client, and run the data check:

```sh
sha256sum /tmp/xray.task78        # 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
sh /tmp/prepare.sh --token "$TOKEN" --plan /tmp/plan.txt --config /tmp/client.json --binary /tmp/xray.task78
cd "/tmp/task78-$TOKEN" && ./xray run -c client.json >/tmp/task78dl-$TOKEN.client.log 2>&1 &
ss -lnt | grep ':1080[1-7]'                              # require 127.0.0.1 only
curl --socks5-hostname 127.0.0.1:<socks> -o /tmp/task78dl-$TOKEN.bin \
  -w '%{http_code} %{size_download} %{time_connect} %{time_total} %{speed_download}' \
  --max-time 30 http://127.0.0.1:19090/payload.bin
sha256sum /tmp/task78dl-$TOKEN.bin                       # must equal the payload SHA-256
```

**Phase 4 — measurements**: `time_connect`, `time_total`, throughput, checksum match,
`/proc/<pid>/status` `VmRSS`/`Threads` on the device, `cat /proc/loadavg` and
`MemAvailable` before and after. No performance statement without these numbers.

**Phase 5 — cleanup after every scenario**: `sh /tmp/cleanup.sh "$TOKEN"`, confirm
`/tmp/task78-$TOKEN` is gone, remove the staged files on their exact paths
(`/tmp/task78dl-$TOKEN.bin`, `/tmp/xray.task78`, `/tmp/client.json`, `/tmp/plan.txt`,
`/tmp/prepare.sh`, `/tmp/cleanup.sh`, `/tmp/plan-template.txt`), and confirm no test
listener remains. On the host, stop the server and helpers by the PIDs recorded in
`$WORK/logs/pids` after re-checking `/proc/<pid>/exe` and the command line.

**Phase 6 — teardown**: no `xray` process on either side, no test listener, no
`/tmp/task78-*`, no test file left under `/tmp`, the firewall untouched (12.1), and the
router configuration unchanged.

**Stop conditions**: architecture, release, SHA-256 or resource mismatch; a listener on
a wildcard or unexpected address; an existing `xray` process on the device; the first
failed data check in a scenario; any step that would need a change to router
configuration, DNS, firewall or routing; any TCP/UDP result that contradicts 12.3.

### 12.8 What remains unverified

* Execution of the ARM64 binary on the device — `Router-verified` stays **NO**.
* Every Xray transport over the device: the probes used plain HTTP and DNS, not Xray.
* REALITY/Hysteria 2 behaviour from the device, CPU/RAM/throughput during a tunnel.
* Why port 53 does not reach a WSL2 socket (12.3.3) — observation only.
* Whether the WSL2 LAN address survives a Windows/WSL restart, and whether the
  owner's inbound allow is preserved by a Windows upgrade.
* Happ's Kill Switch state; both probes ran with Happ connected (`xray.exe` pid 3272 on
  `127.0.0.1:10808/10809/11111`) and were not affected.
## 13. Stage 2A final corrections — address preflight, client lifecycle, approval gate

This section supersedes 12.7 (the Stage 2B plan) and the helper descriptions in
12.4/12.5/12.6 where they describe behaviour that has now changed. It records work
done after an independent audit of 12; the measurements of 12.1–12.3 are unchanged
and were not repeated. Nothing on Windows, in WSL2, on the router or in Happ was
changed, and Stage 2B was not started.

| Level | Result | Evidence |
|---|---|---|
| `Host-verified` | YES | helpers, preflight and self-tests ran on the build host |
| `Network-path-verified` | unchanged from 12.3 | router → WSL2 TCP and UDP probes, measured once; not repeated |
| `Router-verified` | **NO** | no Xray process has run on the device |

### 13.1. B1 — the WSL2 address is resolved on the host, never on the device

12.7 Phase 0 ran `wsl.exe` in a block of OpenWrt commands. The device has no
`wsl.exe` and no WSL interfaces, so that step could never have worked.

The corrected sequence separates the environments:

1. **On Windows/WSL2, before connecting to the device.** `preflight-wsl.sh` reads the
   IPv4 address from the live interface and prints it:

   ```sh
   $ sh tools/xray/preflight-wsl.sh          # prints SERVER_ADDR=192.168.x.y
   ```

   It refuses a missing global address and refuses loopback, `0.0.0.0` and
   link-local values. The address is never assumed: the value measured in 12.2
   (`192.168.1.132`) is only what DHCP had assigned at that moment.
2. **The address is passed to the device explicitly**, as a value in the plan and as
   the `--bind`/`--server-addr` arguments of `render-configs.py` (13.5). No command
   on the device derives it.
3. **Before every scenario** the same script re-checks the captured value:

   ```sh
   $ sh tools/xray/preflight-wsl.sh --expect "$SERVER_ADDR"
   ```

   On a mismatch it exits non-zero and says so. A stale address is never reused: the
   run stops, the address is read again, the configs are re-rendered and the preflight
   is repeated.

Commands are now grouped by environment in 13.5: `Run in WSL2`, `Run on the device`,
`Run in Windows`.

### 13.2. B2 — the client is started by absolute path and cleanup no longer trusts `argv[0]`

The blocking finding: 12.7 started the client as `./xray run -c client.json`, while
`cleanup.sh` required `cmdline[0]` to be exactly `<dir>/xray`. A client started that
way would not be recognised, the directory would be removed and the process would
keep running.

Two changes, so that neither side depends on the other being right:

**Identity is taken from the kernel.** `cleanup.sh` now decides by
`/proc/<pid>/exe` — which the kernel resolves and a process cannot fake — plus the
start-time guard against PID reuse, plus the token directory implicitly contained in
that path. The command line is not consulted at all: `./xray`, `xray` and the
absolute path are the same executable, and a relative launch must not be able to
escape cleanup.

**The run records its PID.** The client is started by absolute path, and its PID is
written to `/tmp/task78dl-<token>.pid`, one PID per line:

```sh
# Run on the device
CLIENT="/tmp/task78-$TOKEN/xray"
"$CLIENT" run -c "/tmp/task78-$TOKEN/client.json" \
  >"/tmp/task78dl-$TOKEN.client.log" 2>&1 &
echo $! >"/tmp/task78dl-$TOKEN.pid"
```

`prepare.sh` refuses to run while such a record exists, so a record is never
silently overwritten.

**After the start, before any data check**, the run verifies:

```sh
# Run on the device
PID=$(cat "/tmp/task78dl-$TOKEN.pid")
[ -d "/proc/$PID" ] || echo "FAIL: client exited immediately"
[ "$(readlink "/proc/$PID/exe")" = "/tmp/task78-$TOKEN/xray" ] || echo "FAIL: unexpected exe"
tr '\0' ' ' <"/proc/$PID/cmdline"            # must show the absolute binary and client.json
netstat -lnt | grep ':1080[1-7]'                  # must be 127.0.0.1 only
```

A scenario whose identity, listener or liveness check fails is failed and the run
stops there; the next scenario is not started.

**Cleanup, in the same system:**

| Situation | Behaviour |
|---|---|
| PID record present, PID running, identity matches | `SIGTERM` that PID, wait up to 10 s, re-verify, then `SIGKILL` if needed, wait up to 3 s |
| PID record present, PID running, identity does not match | `ABORT`: nothing signalled, nothing removed (reused or foreign PID) |
| PID record present, PID already exited | reported as stale, cleanup continues |
| PID record is empty, corrupt, a symlink, not a regular file or foreign-owned | `ABORT`: the process cannot be identified, nothing removed |
| PID record absent | scan of `/proc` by executable path only |
| Several processes for one token | all are stopped before anything is removed |
| Directory gone, record still present | `ABORT`: the recorded process cannot be identified any more |
| Cleanup runs twice | the second run reports `nothing to clean` and exits 0 |
| Any own process survives | `FAIL`, directory kept |
| A listening socket of the stopped process survives | `FAIL`, directory kept |

The directory is removed only after every own process is confirmed gone, and the PID
record is removed together with it. A process that cannot be identified is never
terminated automatically — the earlier behaviour of "assume it is ours" is gone.

### 13.3. B3 — the approval field no longer looks filled in

12.4 (b) generated `APPROVED-BY-OWNER: owner approval <date>, <message or commit>`,
which passed the old non-empty check while containing no decision.

* The template now ships `APPROVED-BY-OWNER: PENDING`.
* `prepare.sh` reads the value and accepts only two forms:

  ```text
  APPROVED-BY-OWNER: commit <7-40 lowercase hex>
  APPROVED-BY-OWNER: message "<owner text, at least 8 characters>"
  ```

* It refuses `PENDING`, `TBD`/`TODO`/`UNSET`/`N/A` prefixes, an empty value, any
  value containing `<...>`, and prose that starts with a word other than `commit` or
  `message`.
* The check is a format gate on a record. It does not verify a signature, a commit's
  content or the identity of the author, and it is never described as proof of
  consent. Stage 2B still requires the owner's explicit permission for that run.

### 13.4. Files transferred to the device

Every file, its source, its destination, its mode, its integrity check and its
removal. Nothing is assumed to exist on the device; `/tmp` is cleared by a reboot.

| File | Source (build host) | Device path | Mode | Integrity check | Needed for | Removed |
|---|---|---|---|---|---|---|
| Xray binary (AArch64) | `~/work/task78-work/build/openwrt-arm64/xray` | `/tmp/xray.task78` | `0700` | `sha256sum` = `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`, size 30015648 | `prepare.sh`, every scenario | `rm -f` after `prepare.sh` copied it; the copy in the test directory goes with `cleanup.sh` |
| Client config | `<work-dir>/configs/client/<scenario>.json` (rendered, `--inline-client-certs`) | `/tmp/client.json` | `0600` | `sha256sum` compared with the host value | `prepare.sh` | `rm -f` after `prepare.sh`; the copy in the test directory goes with `cleanup.sh` |
| `prepare.sh` | `tools/xray/router-tier2/prepare.sh` | `/tmp/prepare.sh` | `0600` (run as `sh /tmp/prepare.sh`) | `sha256sum` compared with the host value | Phase 3 | `rm -f` after the preparation |
| `cleanup.sh` | `tools/xray/router-tier2/cleanup.sh` | `/tmp/cleanup.sh` | `0600` | `sha256sum` compared with the host value | Phase 5, and any abort | `rm -f` at the end of Phase 5 |
| `plan-template.txt` | `tools/xray/router-tier2/plan-template.txt` | `/tmp/plan-template.txt` | `0600` | `sha256sum` compared with the host value | generating `plan.txt` | `rm -f` after `plan.txt` is generated |
| `plan.txt` | generated on the device from the template (13.6) | `/tmp/plan.txt` | `0600` | the four `prepare.sh` plan checks | `prepare.sh` | `rm -f` after `prepare.sh` copied it; the copy in the test directory goes with `cleanup.sh` |
| PID record | written on the device when the client starts | `/tmp/task78dl-<token>.pid` | `0600` | — | cleanup identity | `cleanup.sh` |
| Payload | generated in WSL2, `<work-dir>/tests/serve/payload.bin` | **not transferred**; served by WSL2 on `127.0.0.1:19090` and reached through the tunnel | — | downloaded file's `sha256sum` compared with the payload's | the data check | the download is written to `/tmp/task78dl-<token>.bin` and removed by `cleanup`/`rm -f` |

Why the payload is not copied: the client fetches it through the SOCKS inbound, so
the server side (WSL2) serves it on loopback; a copy on the device would measure
nothing and would bypass the tunnel.

### 13.5. Stage 2B run sequence (not executed)

> Phases 0, 2 and 6 are the revision-6 text: the scenario's server port is an
> explicit validated number, the helpers run as systemd transient units, a helper
> that does not stay active aborts the scenario, and cleanup verifies its own
> checks fail-closed. The unit mechanism is in 15, the abort in 16 and the
> verification corrections in 17.

Supersedes 12.7. Scenarios and ports are unchanged: 18443/10801, 18444/10802,
18445/10803, 18446/10804, 18447/10805, 18448/10806 (TCP), 18449/10807 (UDP/QUIC).

**Phase 0 — on the build host, before contacting the device**

```sh
# Run in WSL2
WORK=/home/user/work/task78-stage2a
REPO=/home/user/work/vpn-manager-openwrt
SERVER_ADDR=$(sh "$REPO/tools/xray/preflight-wsl.sh" | sed -n 's/^SERVER_ADDR=//p')
echo "server address: $SERVER_ADDR"
SERVER_PORT=<scenario server port from matrix.json>   # e.g. 18443 for vless-reality-xhttp
# The scenario port is a number, never a placeholder: it is defined once per scenario
# here and used unchanged by Phase 2 (listener diagnostic) and Phase 6 (verification).
case "$SERVER_PORT" in
'' | *[!0-9]*) echo "FAIL: SERVER_PORT '$SERVER_PORT' is not a decimal port" >&2; exit 1 ;;
esac
{ [ "$SERVER_PORT" -ge 1 ] && [ "$SERVER_PORT" -le 65535 ]; } ||
  { echo "FAIL: SERVER_PORT $SERVER_PORT is outside 1-65535" >&2; exit 1; }
python3 "$REPO/tools/xray/render-configs.py" --work-dir "$WORK" \
  --xray /home/user/work/task78-work/build/wsl2-amd64/xray \
  --templates "$REPO/tools/xray/configs" \
  --bind "$SERVER_ADDR" --server-addr "$SERVER_ADDR" --inline-client-certs
XRAY=/home/user/work/task78-work/build/wsl2-amd64/xray WORK_DIR="$WORK" \
  sh "$REPO/tools/xray/verify-configs.sh"            # 23/23 required
sha256sum /home/user/work/task78-work/build/openwrt-arm64/xray          # must match the manifest
sha256sum "$WORK/configs/client/<scenario>.json" "$REPO/tools/xray/router-tier2/prepare.sh" \
  "$REPO/tools/xray/router-tier2/cleanup.sh" "$REPO/tools/xray/router-tier2/plan-template.txt"
```

**Phase 1 — read-only preflight on the device**

```sh
# Run on the device
uname -m                                             # require aarch64
. /etc/openwrt_release; echo "$DISTRIB_RELEASE $DISTRIB_REVISION"   # require 25.12.6 r33311
df -Pk /tmp | awk 'NR==2 {print $4}'                 # require >= 32768
awk '/^MemAvailable:/ {print $2}' /proc/meminfo      # require >= 65536
for p in /proc/[0-9]*; do [ "$(cat $p/comm 2>/dev/null)" = xray ] && echo "xray running: $p"; done
for t in curl sha256sum jsonfilter hexdump find ls netstat timeout setsid date kill sleep; do printf '%s: ' "$t"; command -v $t || echo MISSING; done
netstat -lntu | grep -E ':(1844[0-9]|1080[1-7])\b' || echo "test ports free"
ls -d /tmp/task78* /tmp/task78dl-* 2>/dev/null || echo "no leftovers"
```

Stop if: architecture or release differ; resources are below the thresholds; any
`xray` process exists; a test port is in use; `curl`, `sha256sum`, `jsonfilter`,
`hexdump`, `find`, `netstat`, `timeout` or `setsid` is missing; a leftover test path
exists.

The list above is the whole of what the plan runs on the device; it was taken from
the image, not from a desktop distribution (13.8, 14.2). `ss` is **not** required and
is never used there — the image has no `ss`, and listening sockets are read with
`netstat -lntu`. `nohup` is absent as well and is not used; the client is detached
with `setsid`. `sleep` accepts whole seconds only, so every wait in the device
scripts counts seconds (`sleep 1`) and no fractional sleep remains.

**Phase 2 — server side in WSL2**, per scenario:

```sh
# Run in WSL2
WORK=/home/user/work/task78-stage2a
TOKEN=task78a
SERVER_PORT=<scenario port>        # the scenario's own server port, from matrix.json
mkdir -p "$WORK/logs"
systemctl --user is-system-running          # must print `running`; stop the run otherwise
sh "$REPO/tools/xray/preflight-wsl.sh" --expect "$SERVER_ADDR"     # must still match
# The port is a number, never a placeholder: an empty or non-numeric value would turn the
# listener patterns below into a wildcard, so it is validated before anything starts.
case "$SERVER_PORT" in
'' | *[!0-9]*) echo "FAIL: SERVER_PORT '$SERVER_PORT' is not a decimal port" >&2; exit 1 ;;
esac
{ [ "$SERVER_PORT" -ge 1 ] && [ "$SERVER_PORT" -le 65535 ]; } ||
  { echo "FAIL: SERVER_PORT $SERVER_PORT is outside 1-65535" >&2; exit 1; }
# One transient unit per role: the unit name task78-<token>-<role> is the identity, so
# there is no PID record. KillMode=control-group (the default, set explicitly) makes a
# stop or an expiry take the whole cgroup, children included. RuntimeMaxSec is the hard
# bound; it is larger than the 180 s scenario budget because the helpers have to outlive
# the client, which starts only after the transfer and the preparation.
#
# A mandatory helper that cannot be started, or that does not stay active, ends the
# scenario here: the units of this token are stopped, their state and the log tails are
# printed, and the shell exits with the failing status, so no transfer and no router-side
# command follows in the same sequence. Only units of task78-$TOKEN are ever named.
scenario_abort() {
  rc=$?
  echo "FAIL: $*" >&2
  for role in http masq server; do
    u="task78-$TOKEN-$role"
    echo "--- $u ---" >&2
    systemctl --user show "$u" -p LoadState -p ActiveState -p SubState -p Result \
      -p ExecMainStatus >&2
    systemctl --user stop "$u" 2>/dev/null || true
  done
  for spec in "http:$WORK/logs/http.log" "masq:$WORK/logs/masquerade.log" \
              "server:$WORK/logs/server-<scenario>.log"; do
    echo "--- tail of ${spec#*:} ---" >&2
    tail -10 "${spec#*:}" >&2
  done
  [ "$rc" -ne 0 ] || rc=1
  exit "$rc"
}
systemd-run --user --unit="task78-$TOKEN-http" \
  --property=KillMode=control-group --property=RuntimeMaxSec=600 --property=TimeoutStopSec=10 \
  --property=StandardOutput=append:"$WORK/logs/http.log" \
  --property=StandardError=append:"$WORK/logs/http.log" \
  -- python3 -m http.server 19090 --bind 127.0.0.1 --directory "$WORK/tests/serve" \
  || scenario_abort "systemd-run could not create task78-$TOKEN-http"
systemd-run --user --unit="task78-$TOKEN-masq" \
  --property=KillMode=control-group --property=RuntimeMaxSec=600 --property=TimeoutStopSec=10 \
  --property=StandardOutput=append:"$WORK/logs/masquerade.log" \
  --property=StandardError=append:"$WORK/logs/masquerade.log" \
  -- python3 "$REPO/tools/xray/testdata/tls-masquerade.py" 19091 \
     "$WORK/secrets/tls-cert.pem" "$WORK/secrets/tls-key.pem" \
  || scenario_abort "systemd-run could not create task78-$TOKEN-masq"
systemd-run --user --unit="task78-$TOKEN-server" \
  --property=KillMode=control-group --property=RuntimeMaxSec=600 --property=TimeoutStopSec=10 \
  --property=StandardOutput=append:"$WORK/logs/server-<scenario>.log" \
  --property=StandardError=append:"$WORK/logs/server-<scenario>.log" \
  -- /home/user/work/task78-work/build/wsl2-amd64/xray run \
     -c "$WORK/configs/server/<scenario>.json" \
  || scenario_abort "systemd-run could not create task78-$TOKEN-server"
# systemd-run returns once the job has started, not once the process has proven that it
# stays up, so every mandatory unit is checked before anything else happens. A unit that
# is `activating`, `failed` or already gone is not active, and the scenario stops.
sleep 1
for spec in "http:$WORK/logs/http.log" "masq:$WORK/logs/masquerade.log" \
            "server:$WORK/logs/server-<scenario>.log"; do
  role=${spec%%:*}
  systemctl --user is-active --quiet "task78-$TOKEN-$role" ||
    scenario_abort "unit task78-$TOKEN-$role is not active; scenario aborted before any router-side step"
done
ss -lntup | grep -E ":($SERVER_PORT|19090|19091)\b"   # only $SERVER_ADDR:<port> and 127.0.0.1 helpers
# `ss` is used here only: this block runs in WSL2, where it exists. The device side
# of the same plan uses `netstat` exclusively.
```

**Phase 3 — transfer and preparation on the device**

```sh
# Run in WSL2 (transfer)
TOKEN=task78a
scp -O /home/user/work/task78-work/build/openwrt-arm64/xray   "root@192.168.1.1:/tmp/xray.task78"
scp -O "$WORK/configs/client/<scenario>.json"                  "root@192.168.1.1:/tmp/client.json"
scp -O "$REPO/tools/xray/router-tier2/prepare.sh"              "root@192.168.1.1:/tmp/prepare.sh"
scp -O "$REPO/tools/xray/router-tier2/cleanup.sh"              "root@192.168.1.1:/tmp/cleanup.sh"
scp -O "$REPO/tools/xray/router-tier2/plan-template.txt"       "root@192.168.1.1:/tmp/plan-template.txt"
```

```sh
# Run on the device (verify and set modes)
sha256sum /tmp/xray.task78                 # 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
sha256sum /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt
chmod 700 /tmp/xray.task78
chmod 600 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt
```

Each `sha256sum` on the device must equal the host value from Phase 0; a mismatch
stops the run before anything is prepared.

**Phase 4 — plan, prepare, start, verify**

```sh
# Run on the device
TOKEN=task78a
sed -e "s/^TOKEN: .*/TOKEN: $TOKEN/" \
    -e "s|^ROLLBACK: .*|ROLLBACK: sh /tmp/cleanup.sh $TOKEN|" \
    -e 's|^APPROVED-BY-OWNER: .*|APPROVED-BY-OWNER: commit <owner decision commit>|' \
    -e "s/^SERVER_ADDR: .*/SERVER_ADDR: <WSL2 address from Phase 0>/" \
    -e "s|^SERVER_CONFIG: .*|SERVER_CONFIG: <rendered server config>|" \
    -e "s/^TEST_PORT: .*/TEST_PORT: <server port>/" \
    -e "s/^CLIENT_SOCKS_PORT: .*/CLIENT_SOCKS_PORT: <socks port>/" \
    -e "s/^TRANSPORT: .*/TRANSPORT: <tcp or udp>/" \
    -e "s/^BINARY_SHA256: .*/BINARY_SHA256: 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca/" \
    -e "s/^PID_FILE: .*/PID_FILE: \/tmp\/task78dl-$TOKEN.pid/" \
    -e "s/^MAX_RUNTIME_SECONDS: .*/MAX_RUNTIME_SECONDS: 180/" \
    -e "s|^STOP_CONDITION: .*|STOP_CONDITION: any failed identity or checksum check|" \
    -e "s|^CLEANUP: .*|CLEANUP: sh /tmp/cleanup.sh $TOKEN|" \
    /tmp/plan-template.txt >/tmp/plan.txt
grep -q '^APPROVED-BY-OWNER:[[:space:]]*commit [0-9a-f]\{7,40\}$' /tmp/plan.txt &&
grep -q "^TOKEN:[[:space:]]*$TOKEN\$" /tmp/plan.txt &&
grep -q '^BIND:[[:space:]]*127\.0\.0\.1$' /tmp/plan.txt &&
grep -qi '^ROLLBACK:[[:space:]]*[^[:space:]]' /tmp/plan.txt && echo "plan checks: PASS"
sh /tmp/prepare.sh --token "$TOKEN" --plan /tmp/plan.txt --config /tmp/client.json --binary /tmp/xray.task78
rm -f /tmp/xray.task78 /tmp/client.json /tmp/plan.txt
CLIENT="/tmp/task78-$TOKEN/xray"
LOG="/tmp/task78dl-$TOKEN.client.log"
PID_FILE="/tmp/task78dl-$TOKEN.pid"
BUDGET=180
DEADLINE=$(( $(date +%s) + BUDGET ))    # 14.3: the scenario's own clock starts here
# setsid detaches the client from this shell, so a dropped SSH session does not
# leave it unattended; `timeout -s TERM 180` is its hard bound and also outlives
# that session, because sshd cannot signal a process it is no longer the parent of.
setsid timeout -s TERM "$BUDGET" "$CLIENT" run -c "/tmp/task78-$TOKEN/client.json" >"$LOG" 2>&1 &
sleep 2
# The recorded PID must be the client's own process: cleanup.sh confirms identity by
# /proc/<pid>/exe == $CLIENT, and the PID of the `timeout` wrapper would not match it.
PID=$(for p in /proc/[0-9]*; do [ "$(readlink "$p/exe" 2>/dev/null)" = "$CLIENT" ] && echo "${p#/proc/}"; done)
[ -n "$PID" ] || echo "FAIL: the client is not running; see $LOG"
printf '%s\n' "$PID" >"$PID_FILE"
[ -d "/proc/$PID" ] && [ "$(readlink "/proc/$PID/exe")" = "$CLIENT" ] || echo "FAIL: client identity"
tr '\0' ' ' <"/proc/$PID/cmdline"            # must show the absolute binary and client.json
netstat -lnt | grep ':1080[1-7]'        # 127.0.0.1 only
[ "$(date +%s)" -lt "$DEADLINE" ] || echo "FAIL: the 180 s budget is already spent; run cleanup"
```

**Phase 5 — data check and measurements**

```sh
# Run on the device
now=$(date +%s)
[ "$now" -lt "$DEADLINE" ] || echo "FAIL: the 180 s budget is exhausted; run cleanup"
[ -d "/proc/$PID" ] || echo "FAIL: the client is gone (its deadline fired); see $LOG"
# The transfer is bounded by the budget that is actually left, not by a fixed 30 s.
curl --socks5-hostname 127.0.0.1:<socks> -o "/tmp/task78dl-$TOKEN.bin" \
  -w '%{http_code} %{size_download} %{time_connect} %{time_total} %{speed_download}' \
  --max-time "$((DEADLINE - now))" http://127.0.0.1:19090/payload.bin
sha256sum "/tmp/task78dl-$TOKEN.bin"     # must equal the payload SHA-256
grep -E 'VmRSS|Threads' "/proc/$(cat "/tmp/task78dl-$TOKEN.pid")/status"
cat /proc/loadavg; awk '/^MemAvailable:/ {print $2}' /proc/meminfo
```

**Phase 6 — cleanup, after every scenario and after any interruption**

```sh
# Run on the device
sh /tmp/cleanup.sh "$TOKEN"      # stops the verified PID(s), removes the directory and the PID record
ls -d "/tmp/task78-$TOKEN" "/tmp/task78dl-$TOKEN.pid" 2>/dev/null || echo "removed"
rm -f "/tmp/task78dl-$TOKEN.bin" "/tmp/task78dl-$TOKEN.client.log" \
      /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt
netstat -lntu | grep -E ':(1844[0-9]|1080[1-7]|19090|19091)\b' || echo "no test listener"
```

```sh
# Run in WSL2
# The unit name is the identity, so cleanup needs no record file. A unit that has already
# gone makes `systemctl stop` exit 5 ("not loaded"); that is tolerated here, and the state
# is checked instead of the exit code. Only units of task78-$TOKEN are ever named, so a
# cleanup never touches another scenario.
#
# Every check below is fail-closed: a failed command, a state field that is not there, a
# port value that is not a number or an unreadable cgroup is a cleanup failure. None of
# them is allowed to look like an empty result and pass as "nothing left".
WORK=/home/user/work/task78-stage2a
TOKEN=task78a
SERVER_PORT=<scenario port>        # the scenario's own server port, from matrix.json
SERVER_CFG="$WORK/configs/server/<scenario>.json"
XRAY=/home/user/work/task78-work/build/wsl2-amd64/xray
CGROUP_ROOT=${CGROUP_ROOT:-/sys/fs/cgroup}   # overridden by the self-test only

case "$SERVER_PORT" in
'' | *[!0-9]*) echo "FAIL: SERVER_PORT '$SERVER_PORT' is not a decimal port" >&2; exit 1 ;;
esac
{ [ "$SERVER_PORT" -ge 1 ] && [ "$SERVER_PORT" -le 65535 ]; } ||
  { echo "FAIL: SERVER_PORT $SERVER_PORT is outside 1-65535" >&2; exit 1; }
command -v ss >/dev/null 2>&1 || { echo "FAIL: ss is not available" >&2; exit 1; }

for role in http masq server; do
  systemctl --user stop "task78-$TOKEN-$role" 2>/dev/null || true
done

fail=0

# 1. A unit of this token is either gone with its absence confirmed by systemd, or loaded
#    and neither active nor activating. A failed `systemctl show`, a missing field or a
#    LoadState/ActiveState this plan does not expect is a failure, not an empty answer.
verify_unit() {
  u=$1
  out=$(systemctl --user show "$u" -p LoadState -p ActiveState -p ControlGroup 2>&1)
  rc=$?
  if [ "$rc" -ne 0 ]; then
    echo "FAIL: systemctl show $u exited $rc: $out" >&2
    fail=1
    return
  fi
  load=$(printf '%s\n' "$out" | sed -n 's/^LoadState=//p')
  state=$(printf '%s\n' "$out" | sed -n 's/^ActiveState=//p')
  cg=$(printf '%s\n' "$out" | sed -n 's/^ControlGroup=//p')
  if [ -z "$load" ] || [ -z "$state" ]; then
    echo "FAIL: systemctl show $u returned no LoadState/ActiveState: $out" >&2
    fail=1
    return
  fi
  case "$load" in
  not-found) return 0 ;;   # absence is positively confirmed by systemd
  loaded) ;;
  *)
    echo "FAIL: unit $u has LoadState=$load" >&2
    fail=1
    return
    ;;
  esac
  case "$state" in
  active | activating | deactivating | reloading)
    echo "FAIL: unit $u is still $state" >&2
    fail=1
    ;;
  inactive | failed) ;;
  *)
    echo "FAIL: unit $u has ActiveState=$state" >&2
    fail=1
    ;;
  esac
  # A loaded unit may keep its cgroup for a moment: the path must be readable and hold no
  # process. An empty ControlGroup means systemd already released it.
  [ -n "$cg" ] || return 0
  [ -d "$CGROUP_ROOT$cg" ] || return 0
  if [ ! -r "$CGROUP_ROOT$cg/cgroup.procs" ]; then
    echo "FAIL: $CGROUP_ROOT$cg/cgroup.procs is not readable" >&2
    fail=1
    return
  fi
  procs=$(tr '\n' ' ' <"$CGROUP_ROOT$cg/cgroup.procs" 2>/dev/null)
  if [ $? -ne 0 ]; then
    echo "FAIL: cannot read $CGROUP_ROOT$cg/cgroup.procs" >&2
    fail=1
    return
  fi
  [ -z "$procs" ] || {
    echo "FAIL: the cgroup of $u still holds:$procs" >&2
    fail=1
  }
}

# 2. No listener on the scenario's own server port or on the two helper ports, TCP and
#    UDP alike. `ss` reports an unusable filter on stderr and still exits 0, so its stderr
#    and its status are both checked: a broken check must fail the cleanup instead of
#    looking like a free port.
verify_port() {
  p=$1
  err=$(mktemp) || {
    echo "FAIL: cannot create a temporary file for the ss error output" >&2
    fail=1
    return
  }
  out=$(ss -lntuH "sport = :$p" 2>"$err")
  rc=$?
  errtext=$(cat "$err" 2>/dev/null)
  rm -f "$err"
  if [ "$rc" -ne 0 ] || [ -n "$errtext" ]; then
    echo "FAIL: ss could not check port $p (exit $rc): $errtext" >&2
    fail=1
    return
  fi
  [ -z "$out" ] || {
    echo "FAIL: port $p still has a listener: $out" >&2
    fail=1
  }
}

# 3. No Xray process of this scenario. The identity is this scenario's own config path as
#    an argument plus the kernel-resolved executable: another scenario runs the same
#    binary with another config and is not attributed here. The scan is read-only and
#    signals nothing. A process that carries this config but is not that binary cannot be
#    attributed either way and fails the verification instead of being ignored.
verify_xray() {
  left=""
  for proc in /proc/[0-9]*; do
    pid=${proc#/proc/}
    [ "$pid" = "$$" ] && continue
    [ "$pid" = "$PPID" ] && continue
    exe=$(readlink "$proc/exe" 2>/dev/null)
    cmd=$(tr '\0' '\n' <"$proc/cmdline" 2>/dev/null)
    cmd_ok=$?
    if [ "$exe" = "$XRAY" ]; then
      if [ "$cmd_ok" -ne 0 ]; then
        echo "FAIL: cannot read the command line of pid $pid running $XRAY; identity unverified" >&2
        fail=1
        continue
      fi
      printf '%s\n' "$cmd" | grep -qxF -- "$SERVER_CFG" && left="$left $pid"
      continue
    fi
    if [ "$cmd_ok" -eq 0 ] && printf '%s\n' "$cmd" | grep -qxF -- "$SERVER_CFG"; then
      echo "FAIL: pid $pid ($exe) runs with $SERVER_CFG but is not $XRAY; identity unverified" >&2
      fail=1
    fi
  done
  [ -z "$left" ] || {
    echo "FAIL: the Xray process of this scenario is still running:$left" >&2
    fail=1
  }
}

for role in http masq server; do
  verify_unit "task78-$TOKEN-$role"
done
for p in "$SERVER_PORT" 19090 19091; do
  verify_port "$p"
done
verify_xray

# 4. Units of other scenarios are reported, never stopped: a leftover of another token is
#    the operator's to resolve, and its presence does not make this cleanup fail.
systemctl --user list-units 'task78-*' --all --no-legend --plain

[ "$fail" -eq 0 ] || {
  echo "FAIL: cleanup of task78-$TOKEN did not complete; do not continue to the next scenario" >&2
  exit 1
}
systemctl --user reset-failed "task78-$TOKEN-*" 2>/dev/null || true   # free the names for a re-run
echo "cleanup verified: no unit, cgroup, listener or Xray process of task78-$TOKEN remains"
```

**Stop conditions**: the WSL2 user manager does not report `running`; a helper unit
is not active after it was started; address re-check fails; SHA-256 or mode mismatch; any leftover
test path; a client whose liveness, `exe` or listener check fails; a failed data
check in a scenario; a cleanup that aborts; any step that would require changing
router configuration, DNS, firewall or routing.

### 13.6. Verification in this revision

| Check | Result |
|---|---|
| `router-tier2/selftest.sh` | **85 PASS, 0 FAIL, 0 SKIP** (was 45), covering the plan and approval gate, the PID-record and lifecycle cases, the address preflight and every previous case |
| `prepare.sh` leftover-record refusal | refused: `/tmp/task78dl-<token>.pid already exists …` |
| Relative launch `./xray` | cleanup recognised and stopped it (the blocking case) |
| Corrupt / empty PID record | refused, directory preserved |
| Foreign or reused PID | refused, foreign process untouched, directory preserved |
| Stale record (exited PID) | recognised as `already exited`, directory and record removed |
| Two processes for one token | both stopped, directory removed |
| Repeated cleanup | second run exits 0 with `nothing to clean` |
| Listening socket | stand-in on `127.0.0.1:18455` stopped, port free afterwards |
| Address preflight | current address accepted, stale address refused, no hard-coded address in the script |
| Mode readback without `stat` | on the device `ls -ld` returns `-rwx------`, `-rw-------` and `drwx------`; `prepare.sh` compares exactly those forms |
| Stage-1 render / `verify-configs.sh` | 23 configs, **23 PASS, 0 FAIL, 0 SKIP**, exit 0 |
| Host-to-host `host-tests.sh` | **7/7 scenarios × 3 runs**, 4 MiB, `sha_match=yes`, HTTP 200, no listener left |
| Artifact integrity | ARM64 `1d2987a9…54ca` (30015648 B), AMD64 `a16afe3a…0771` (32260256 B), `xray version` 26.11.9 |
| Residue | no test listener, no `/tmp/task78-*`, no `/tmp/task78dl-*`, no stand-in process |

### 13.7. What remains unverified

* Execution of the ARM64 binary on the device — `Router-verified` stays **NO**.
* Every Xray transport, the tunnel and the data check over the device: the plan is
  written, not run.
* The cleanup path against a real Xray process on the device: it is exercised with
  stand-in processes on the build host (same executable path, same PID record), not
  with Xray on the router.
* Whether DHCP keeps the WSL2 address across a restart, and whether the owner's
  inbound allow survives a Windows upgrade (12.3.3/12.8 remain open).
### 13.8. Fourth defect found on the device: `stat` is missing

While checking the commands of 13.5 against the real device, `stat` turned out to be
absent from the OpenWrt 25.12.6 base image:

```text
stat: MISSING        (command -v stat)
busybox stat         -> stat: applet not found
```

Both device-side helpers used it — `prepare.sh` read every mode back with
`stat -c '%a'`, `cleanup.sh` checked the owner of the directory and of the PID
record with `stat -c '%u'` — so on this device every preparation would have failed
with "could not read the mode", and every cleanup with an unowned-directory abort.
This is the same class as the `od` finding of 12.5: a coreutils tool that a desktop
distribution always has and this image does not.

Replacements, both verified on the device in this revision:

* mode readback uses `ls -ld` and compares the symbolic form; the device returns
  `-rwx------` for `0700`, `-rw-------` for `0600` and `drwx------` for a `0700`
  directory, which is exactly what `prepare.sh` now expects;
* ownership uses the shell's `test -O` (`[ -O path ]`), which the busybox `test`
  supports on this image, instead of comparing a numeric uid.

Related absences found in the same pass, already accounted for: `ss` is missing (the
device has `netstat`, which the plan now uses), and `getconf` is missing (the
existing `getconf CLK_TCK || 100` fallback applies; the device's `CLK_TCK` is 100).
`od`, `python3`, `tftp` and `openssl` remain absent as recorded in 12.5.

What this does **not** establish: `prepare.sh` and `cleanup.sh` have still never been
executed on the device with the real binary. Their device-side tool requirements are
now checked against the running image, and their logic is exercised on the build
host, which is not the same as a run on the router.

## 14. Revision 3 — corrections after the audit of `fc66570`

Three findings of the independent audit of `fc6657095ef013c7bae329ebe4bf096c291ce77`
are corrected here: the unsafe WSL2 cleanup (14.1), the device tool set (14.2) and the
`MAX_RUNTIME_SECONDS` field that bounded nothing (14.3). 14.4 lists every changed
file, 14.5 the tests that were run, 14.6 what remains open.

Scope of this revision: code, tests and documentation in
`task-78-stage-2a-preflight`, plus host and WSL2 checks. No step of Stage 2B was
executed (14.7), nothing was copied to the device, no Xray was started on it and no
router setting was read or written. `Router-verified: NO` is unchanged.

> **Revision 4 note.** The WSL2 mechanism described in 14.1 and 14.3 —
> `tools/xray/wsl-procs.sh` — was itself replaced by systemd transient units; 15 has
> the measurement, the comparison and the plan text that applies now. Sections 14.1
> and 14.3 are kept as the record of revision 3.

### 14.1. Finding 1 — the WSL2 cleanup signalled PIDs it had not identified

> **Superseded in revision 4.** This helper has been removed; the current mechanism is
> in 15.4. The finding, the reasoning and the cases below are the record of revision 3.

The audit quoted 13.5 Phase 6:

```sh
for pid in $(awk '{print $2}' "$WORK/logs/pids"); do kill "$pid"; done   # identity re-checked before each kill
```

The comment was false. The PID file was a plain list of `role pid` lines written by
whoever started the process, and the loop killed every PID in it: nothing compared
the executable, the start time or the job, so a reused PID, a truncated file or a
hand-edited line would have terminated an unrelated process.

**Mechanism.** A separate helper, `tools/xray/wsl-procs.sh`, now owns the WSL2
lifecycle. It is a shell script with no dependencies beyond `/proc`, `readlink` and
`sha256sum`, and it takes subcommands instead of a list of PIDs:

```text
wsl-procs.sh start --record FILE --role NAME [--timeout SECONDS] [--log FILE] -- CMD [ARG...]
wsl-procs.sh stop  --record FILE
wsl-procs.sh list  --record FILE
```

Every started process appends one line to the record:

```text
role=server pid=1234 exe=/path/xray start=1767225600 argv=<sha256> [child=1235 childexe=/usr/bin/xray]
```

| Field | What it proves |
|---|---|
| `exe` | the kernel-resolved executable (`/proc/<pid>/exe`), not `argv[0]` |
| `start` | the process start time in epoch seconds: `/proc/stat` `btime` + field 22 of `/proc/<pid>/stat` / `CLK_TCK`, which a reused PID cannot reproduce |
| `argv` | sha256 of the NUL-separated command line, so the same binary doing another job is not this job |
| `role` | the job name the operator chose, reported in every message |
| `child`/`childexe` | the first child of a `timeout` wrapper, so the wrapped process is covered too |

`stop` verifies the whole record first and signals nothing until every line passes:

| Situation | Behaviour |
|---|---|
| every line matches, process running | `SIGTERM`, wait up to 10 s, re-verify executable and start time, then `SIGKILL` only for the confirmed process, wait up to 3 s |
| the executable differs (`/proc/<pid>/exe`) | `ABORT`: nothing signalled, record kept |
| the start time differs (PID reused) | `ABORT`: nothing signalled, record kept |
| the command line hash differs | `ABORT`: nothing signalled, record kept |
| the process already exited | reported as `already exited`, its line skipped, the rest still handled |
| every recorded process already exited | `no recorded process is still running`, record removed, exit 0 |
| record absent | `nothing to stop`, exit 0 (a second cleanup is a no-op) |
| record empty, unparsable or not a regular file | `ABORT`: nothing can be identified, nothing signalled |
| a recorded process survives escalation | `FAIL`, record kept for inspection |
| several processes for one scenario | all are verified, then all are stopped before the record is removed |

No process is ever selected by name: the only PIDs that can be signalled are the ones
written in the record, and only after all three checks. `pkill`, `killall` and
pattern-wide termination appear nowhere in the helper, and the earlier `awk`-and-
`kill` loop is gone from the plan.

**Coverage of the finding's cases** (14.5): normal stop, already exited, repeated
cleanup, reused PID, same name in another path (similar parameters, different
executable), start-time mismatch, two processes for one scenario, refusal on
ambiguous identity and proof that a foreign process stays alive.

### 14.2. Finding 2 — `ss` in the device stop condition, and two more device tools

The stop condition of Phase 1 still named `ss`, which the image does not have
(13.8). It now reads:

```text
Stop if: … `curl`, `sha256sum`, `jsonfilter`, `hexdump`, `find`, `netstat`,
`timeout` or `setsid` is missing; a leftover test path exists.
```

Every command of every phase was then checked against the tool set of the running
image rather than against a desktop distribution:

| Phase | Needs | Present on the device |
|---|---|---|
| 1, preflight | `uname`, `df`, `awk`, `cat`, `netstat`, `command -v` | yes |
| 3, transfer and modes | `sha256sum`, `chmod` | yes |
| 4, plan and start | `sed`, `grep`, `date`, `readlink`, `setsid`, `timeout`, `netstat`, `kill`, `sleep` | yes |
| 5, data check | `curl` (`--socks5-hostname`), `sha256sum`, `date` | yes |
| 6, cleanup | `cleanup.sh` (13.8: `ls -ld`, `[ -O ]`, `netstat`), `rm` | yes |

Not used anywhere on the device, because absent (each verified by `command -v` in
12.5, 13.8 or the probe of 14.3): `ss`, `nohup`, `stat`, `od`, `getconf`, `python3`,
`openssl`, `tftp`. Listening sockets on the device
are read with `netstat -lnt` / `netstat -lntu` throughout; `ss` is used only in the
WSL2 block, where `netstat` is the tool that is missing. No package is installed and
no OpenWrt setting is changed to make a tool available.

Two further defects surfaced from the same check and are fixed in this revision:

* `cleanup.sh` waited for a process to exit with `sleep 0.2`, which this `sleep`
  rejects (`sleep: invalid number '0.2'`). Under `set -e` that made the wait loop
  abort the whole cleanup on the first iteration — the device would have reported a
  cleanup failure while the process was still being stopped. The waits now count
  whole seconds (`TERM_WAIT=10`, `KILL_WAIT=3`, `sleep 1`), which is also what the
  documented "wait up to 10 s / 3 s" always meant.
* `nohup` is absent as well, so the plan no longer uses it: the client is detached
  with `setsid`, which the image has (14.3).

### 14.3. Finding 3 — `MAX_RUNTIME_SECONDS: 180` bounded nothing

The field was text in a file. Nothing stopped the client, nothing stopped a transfer
and nothing happened when the operator's session died.

**Device side.** The client is now started as

```sh
DEADLINE=$(( $(date +%s) + BUDGET ))
setsid timeout -s TERM "$BUDGET" "$CLIENT" run -c "…/client.json" >"$LOG" 2>&1 &
PID=$(for p in /proc/[0-9]*; do [ "$(readlink "$p/exe")" = "$CLIENT" ] && echo "${p#/proc/}"; done)
printf '%s\n' "$PID" >"$PID_FILE"
```

* `timeout -s TERM 180` is the bound: it covers the launch, the transfer and the
  check, because the client lives through all three. When it fires, the client gets
  `SIGTERM` and exits; `timeout` returns 124, and the start block reports the client
  as gone, so an expired scenario cannot be read as a passing one.
* `setsid` detaches the client from the SSH session: it is not in the login shell's
  session any more, so an interrupted SSH connection cannot leave it in an unknown
  state, and `timeout` keeps counting in the new session.
* The recorded PID is the client's own, not the wrapper's, because `cleanup.sh`
  confirms identity with `/proc/<pid>/exe == <dir>/xray`; a wrapper PID would have
  failed that check and left the client unmanaged.
* `DEADLINE` is the scenario's own clock, checked in Phase 4 and again in Phase 5
  before the transfer, and the transfer uses the remaining time
  (`curl --max-time $((DEADLINE - now))`) instead of a fixed 30 s. So the 180 s also
  bounds the *steps*, not only the process; `curl --max-time` alone is no longer the
  only limit.

**WSL2 side.** Each helper (HTTP, TLS masquerade, server) is a transient unit with
`RuntimeMaxSec` and `KillMode=control-group`, so it expires even when the operator's
shell disappears and a stop takes its whole cgroup (15.4). Revision 3 wrapped the same
three helpers in `wsl-procs.sh start --timeout 180`; the bound is the same in kind, and
the identity is now the unit name instead of a record line.

**Interruption of the controlling process.** The interrupted-session case was tested
on the build host: a shell starts a bounded process and exits immediately; the
process and its wrapped child still end at the deadline (14.5), because neither is
a child of the shell any more. On the device the same property comes from `setsid`
plus a bound that lives in the started process.

**Limitation, stated rather than hidden.** If the client ignored `SIGTERM`, the
deadline would signal it but not escalate, since the busybox `timeout` on this image
was not verified to support `--kill-after`, and a dying SSH session cannot escalate
anything. The recovery procedure is then:

1. the PID record `/tmp/task78dl-<token>.pid` still identifies the process, and
   `cleanup.sh` escalates `SIGTERM` → `SIGKILL` for the verified process;
2. if cleanup itself cannot confirm the identity, it changes nothing — the process
   then still belongs to `/tmp/task78-<token>/xray`, which the last resort clears:
   `reboot` (the test directory and the record are in `/tmp`);
3. a client that never got its `SIGTERM` because the device was powered off is gone
   with the power loss.

What is **not** claimed: the `timeout`/`setsid` behaviour on the device was
established by the read-only probe of the previous revision (`timeout -s TERM 1
sleep 5` → exit 124, signal delivered to the child; `setsid` present; `nohup`
absent; `sleep 0.2` rejected). No new command was run on the device for this
revision, and no Xray was started there.

### 14.4. Files changed in this revision

| File | Change | Why |
|---|---|---|
| `tools/xray/wsl-procs.sh` | **new** | verified start/stop of WSL2 helpers: record with executable, start time and command-line hash; refusal instead of a blind signal; bounded `SIGTERM` → `SIGKILL`; optional hard deadline |
| `tools/xray/wsl-procs-selftest.sh` | **new** | 31 assertions covering the nine cases required by the finding plus the deadline, the controller-exit case and a real HTTP helper |
| `tools/xray/router-tier2/cleanup.sh` | waits use `sleep 1` with `TERM_WAIT=10`/`KILL_WAIT=3` | `sleep 0.2` is invalid on the device and aborted cleanup there |
| `tools/xray/router-tier2/plan-template.txt` | `MAX_RUNTIME_SECONDS` describes a real bound | the field was text only; it now documents how it is enforced and what the recovery step is |
| `tools/xray/README.md` | one paragraph on `wsl-procs.sh` and the device bound | the helpers must be discoverable from the README that lists the rest |
| `analysis/78-xray-build-integration.md` | 13.5 Phase 1/2/4/5/6 updated, §14 added | the plan must describe the corrected mechanism, and the audit findings must be recorded with their evidence |

No other file changed: the device helpers `prepare.sh` and `selftest.sh` are untouched
in this revision, and no artifact, config template or manifest was modified (14.5
shows their checksums unchanged). Revision 4 (15) removes `tools/xray/wsl-procs.sh`
and `tools/xray/wsl-procs-selftest.sh`, so the rows above that describe them belong to
revision 3.

### 14.5. Tests run for this revision

All of them on the build host (WSL2) against copies of the working tree; the device
was not contacted and the router was not touched.

| Check | Command | Result |
|---|---|---|
| WSL2 lifecycle, new | `sh tools/xray/wsl-procs-selftest.sh` | **31 PASS, 0 FAIL** |
| — normal stop | start `sleep 60`, `stop` | process gone, record removed, exit 0 |
| — already exited | start `sleep 3`, wait 5, `stop` | `already exited`, record removed, exit 0 |
| — repeated cleanup | `stop` again | `nothing to stop`, exit 0 |
| — reused/foreign PID | record names a live PID with another executable | `ABORT`, nothing signalled, foreign process alive |
| — same name, other path | `…/a/tool` recorded, `…/b/tool` running | `ABORT`, process alive |
| — start-time mismatch | record's `start` altered | `ABORT`, process alive |
| — two processes, one scenario | two `start` lines, one `stop` | both gone |
| — empty record | `stop` on an empty file | `ABORT`, nothing signalled |
| — hard deadline | `start --timeout 2 -- sleep 30` | wrapper and child gone after 5 s |
| — deadline after controller exit | start from a shell that exits at once | still gone at the deadline |
| — real helper | `python3 -m http.server` recorded, fetched, stopped | payload served, then port closed |
| Router-tier2 helpers | `sh tools/xray/router-tier2/selftest.sh` | **85 PASS, 0 FAIL, 0 SKIP** |
| Stage-1 configs | `sh tools/xray/verify-configs.sh` | **23 required PASS, 0 FAIL, 0 SKIP** |
| Host-to-host transfers | `sh tools/xray/host-tests.sh` ×3 | 3 × **21/21 `sha_match=yes`**, HTTP 200 each run, no listener left |
| Artifact integrity | `sha256sum` of both builds | ARM64 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (30015648 B), AMD64 `a16afe3ab9d10bb06c06f4a7a7d4747d65e60c8ea367971ac0dda7a7df000771` (32260256 B), `Xray 26.11.9` — unchanged |
| Residue | `ss -lntup`, process scan, `/tmp` scan | no test listener on 1844x/19090/19091/1080x, no test process, no `/tmp/task78*` |

These are host and WSL2 results. The `wsl-procs.sh` rows are revision 3; revision 4
runs the unit checks of 15.6 instead. They exercise the logic with stand-in processes and
with the real AMD64 binary over loopback; they are **not** router results and do not
establish anything about the ARM64 binary on the device.

### 14.6. What remains unverified after this revision

* Execution of the WSL2 helper units of 15.4, `prepare.sh` and `cleanup.sh` on the
  device: none of
  them has been run there. `cleanup.sh`'s waits are now compatible with the image's
  `sleep`, but that is a code-level conclusion, not a run.
* `timeout` escalation (`--kill-after`) on this busybox: not verified, therefore not
  used, therefore the manual recovery in 14.3 stands.
* `setsid timeout … xray` against the real client on the device: the plan is written,
  not executed.
* Whether DHCP keeps the WSL2 address across a restart, and whether the owner's
  inbound allow survives a Windows upgrade (12.3.3, 12.8).
* Windows → WSL2 TCP, which did not work in Stage 2A and whose cause is still not
  established (§12); it does not affect the router → WSL2 path the plan uses.

### 14.7. Stage 2B was not run

No scenario was executed: no Xray on the device, no binary or test environment
copied to it, no `prepare.sh` or `cleanup.sh` run there, no UCI, firewall, routing,
DNS, package or service change on OpenWrt, and no change to Windows Firewall, the
Hyper-V firewall, `.wslconfig`, the WSL2 mode, routes or Happ in this revision. The
network probes of Stage 2A were not repeated. Stage 2B remains a separate decision
of the owner after this audit.

## 15. Revision 4 — the WSL2 process lifecycle is systemd's

Revision 3 answered the audit finding of 14.1 with an own helper,
`tools/xray/wsl-procs.sh`: it recorded a PID, the executable path, the start time and
a command-line hash, and stopped a process only after re-verifying all of them. It
worked, and its self-test passed. But it re-implemented, with `/proc` and an
escalation loop of our own, what the init system of the instance already provides.

This revision asks a narrower question: does the systemd of this WSL2 instance cover
the same requirements? It does (15.3, 15.4), so the helper and its self-test are
removed and the plan uses the native commands. No new daemon, supervisor or process
manager is added; there is now one mechanism fewer, not one more.

### 15.1. What this instance actually provides (read-only)

| Item | Measured | How |
|---|---|---|
| PID 1 | `systemd`, `/sbin/init` | `ps -p 1 -o pid=,comm=`, `readlink /proc/1/exe` |
| systemd enabled for WSL | `[boot]` `systemd=true` | `cat /etc/wsl.conf` |
| Manager state | `running` | `systemctl is-system-running` |
| Version | `systemd 255 (255.4-1ubuntu8.19)`, `default-hierarchy=unified` | `systemctl --version` |
| Cgroup | `cgroup2fs`; a `wsl.exe` shell itself sits in `0::/non-systemd` | `stat -fc %T /sys/fs/cgroup`, `cat /proc/self/cgroup` |
| Tools | `/usr/bin/systemctl`, `/usr/bin/systemd-run`, `/usr/bin/systemd-analyze`, `/usr/bin/loginctl`, `/usr/bin/busctl` | `command -v` |
| User manager | `user@1000.service` active, `XDG_RUNTIME_DIR=/run/user/1000`, system bus socket present | `systemctl is-active`, `loginctl list-sessions` |
| Non-interactive root | **not available**: `sudo -n true` fails, a password is required | `sudo -n true` |

The last row decides the design: a system-scope transient unit needs root, and root
needs a password that an unattended scenario must not prompt for. The plan therefore
uses `systemd-run --user`, and its units live under
`user.slice/user-1000.slice/user@1000.service/app.slice/`.

`ss` exists in WSL2 and stays in the WSL2 blocks; the device side keeps `netstat`
(14.2). No package was installed and no WSL or Windows setting was changed.

### 15.2. Sources

* `systemd-run(1)` — `--unit=`, `--property=`: a command becomes a transient
  `.service` unit that "will show up in the output of `systemctl list-units`".
* `systemd.service(5)`, `RuntimeMaxSec=`: "if the service has been active for longer
  than the specified time it is terminated and put into a failure state".
* `systemd.service(5)`, `TimeoutStopSec=`: the time to wait for the service to stop,
  after which it "will be forcibly terminated by `SIGKILL` (see `KillMode=`)".
* `systemd.kill(5)`, `KillMode=`: `control-group` kills "all remaining processes in
  the control group of this unit" on stop; "Defaults to `control-group`".
* `systemd.exec(5)`, `StandardOutput=`: the `append:` form appends to a file instead
  of truncating it.

Pages read at `freedesktop.org/software/systemd/man/latest/` via `man7.org`, which
documents systemd 262 — newer than the 255.4 installed here — so every property used
below was also reproduced on this instance. 15.3 is the measurement, not a quotation.

### 15.3. Measured behaviour on this instance

| # | Probe | Result |
|---|---|---|
| P1 | `systemd-run --user --unit=t78-probe-a /bin/sleep 300`, then `systemctl show` | `ActiveState=active`, `MainPID=393`, `KillMode=control-group`, `ControlGroup=/user.slice/user-1000.slice/user@1000.service/app.slice/t78-probe-a.service`, `CollectMode=inactive-or-failed` |
| P2 | unit running `sh -c 'sleep 300 & sleep 300 & wait'`, then `systemctl stop` | the cgroup held three PIDs; after the stop the unit was `inactive`/`success` and the cgroup was gone |
| P3 | the same shape with `RuntimeMaxSec=3`, timed | unit `failed`, `Result=timeout`, `ExecMainStatus=15`, elapsed **3 s**, no process and no listener left |
| P4 | `KillMode=control-group`, `mixed`, `process`, each stopped | 0, 0 and **2** processes left: only the cgroup modes cover the grandchildren, so `control-group` is set explicitly |
| P5 | `stop` twice, then `stop` of a name that never existed | `0`, then `5` (`Unit … not loaded`), then `5` — no side effect in either case |
| P6 | `systemd-run` with a name that is still loaded | refused: `Unit t78-probe-e1.service was already loaded or has a fragment file.`; after `reset-failed` the name starts again |
| P7 | `TimeoutStopSec=5` against a process that traps `SIGTERM` | stop took **5 s**, then the cgroup was empty and `Result=timeout` |
| P8 | `--property=StandardOutput=append:FILE` (and stderr) | both streams landed in the file |
| P9 | default environment of a unit | `cwd=/home/user`, `PATH` includes `/usr/bin` |
| P10 | two units named `task78-demo-*`, one `stop` call | both listed by prefix, both stopped, no process left |
| P11 | unit started in one `wsl.exe` session, inspected from a second | still `active`, same `MainPID`, listener open; stopped from the second session, listener closed |
| P12 | P11 with the real AMD64 `xray run -c …/vless-reality-xhttp.json` | `active`, listener on `127.0.0.1:18443`, same `MainPID` across the two sessions, stopped cleanly |

### 15.4. Requirement-by-requirement comparison

| # | Requirement | `wsl-procs.sh` (revision 3) | systemd transient units (revision 4) |
|---|---|---|---|
| 1 | Start Xray and the HTTP/TLS helpers | own `start` subcommand, `nohup`, optional `timeout` wrapper, log redirect | `systemd-run --user --unit=… --property=… -- cmd`; measured with the real `xray run`, `python3 -m http.server` and a TLS-helper-shaped unit |
| 2 | Unique identification of a scenario | a record line per process: role, PID, exe, start epoch, argv hash, all re-checked on stop | the unit name `task78-<token>-<role>`; membership is the kernel cgroup; a duplicate name is refused (P6) |
| 3 | 180 s runtime limit | `--timeout 180` → `timeout -s TERM 180` wrapper | `RuntimeMaxSec=` on the unit; ends the unit and its whole cgroup (P3). The client keeps its device-side 180 s bound (14.3) |
| 4 | Correct stop after the test | `SIGTERM` → 10 s → re-verify → `SIGKILL` → 3 s, plus the wrapper's first child | `systemctl --user stop`; `KillMode=control-group` + `TimeoutStopSec=10` give the same order without our own loop (P4, P7) |
| 5 | Safe repeated cleanup | second `stop` prints `nothing to stop`, exit 0; an empty or corrupt record aborts | second `stop` exits 5 and changes nothing (P5); the documented cleanup ignores that code and checks state; `reset-failed` frees the name for a re-run |
| 6 | No effect on foreign processes | only recorded PIDs, only after exe/start/argv checks | only the unit's cgroup; a foreign process started in another cgroup survived a stop and kept its listener, and was then closed by its own owner |
| 7 | Closing the controlling session | `nohup` + `timeout` keep the process, the record still identifies it | the unit belongs to `user@1000.service`: P11/P12 started it in one session, found it active and stopped it from the next. `systemd-run(1)` documents that `user@.service` ends with the last session; if that happened here, the unit and its cgroup would be terminated with it — which is not an orphan either |
| 8 | Proof that processes and listeners are gone | `alive` per recorded PID after escalation, `FAIL` if one survived | `systemctl show` state, the cgroup's `cgroup.procs`, the `ss` socket filter and a read-only process scan; cleanup reports success only when all of them pass (16.2) |

What is **not** better: systemd proves which processes belong to the unit, not that the
executable is the expected file. Neither did the helper — it compared the path, not the
content — and the artifact's SHA-256 is checked separately in Phase 0 and again after
the transfer, so nothing was lost here. A command line with a wrong path makes the
unit fail at once instead of starting, which the post-start check reports as
"not active" together with the unit's state and the log tail.

Two behaviours deserve to be stated rather than assumed:

* the bound for the WSL2 helpers is **600 s, not 180 s**. The 180 s budget belongs to
  the client, which starts only after the transfer and the preparation, so helpers
  bounded at 180 s could expire in the middle of a legitimate run. 600 s is still a
  hard bound: a helper cannot outlive the run even if the operator disappears;
* `RuntimeMaxSec` ends a unit in `failed` with `Result=timeout` (P3). A scenario must
  read that state — a helper that expired must not be read as a successful one, just
  as `timeout`'s exit status 124 on the device must not be.

### 15.5. Files changed in this revision

| File | Change | Why |
|---|---|---|
| `tools/xray/wsl-procs.sh` | **removed** | its PID record, start-time check, argv hash and escalation loop are replaced by the unit name, the cgroup and `KillMode`/`TimeoutStopSec` |
| `tools/xray/wsl-procs-selftest.sh` | **removed** | it tested a mechanism that no longer exists |
| `tools/xray/wsl-units-selftest.sh` | **new** | 40 assertions over the documented sequence: a real Xray unit, an HTTP helper unit, expiry, repeated cleanup, a foreign process, name reuse, several units stopped in one call, residue |
| `analysis/78-xray-build-integration.md` | 13.5 Phase 2 and Phase 6 rewritten, stop conditions extended, notes in 12.7 and 14, section 15 added | the plan must describe the mechanism that is actually used |
| `tools/xray/README.md` | the `wsl-procs.sh` paragraph replaced | the README is the entry point for the helpers |

No device-side file changed: `prepare.sh`, `cleanup.sh`, `plan-template.txt`,
`router-tier2/selftest.sh`, the config templates, `matrix.json` and the renderer are
untouched by this revision.

### 15.6. Checks run

| Check | Command | Result |
|---|---|---|
| Unit lifecycle, new | `sh tools/xray/wsl-units-selftest.sh` | **40 PASS, 0 FAIL**, exit 0 |
| — real Xray in a unit | `systemd-run … xray run -c …/vless-reality-xhttp.json` | unit active, `KillMode=control-group`, `RuntimeMaxSec=2min`, listener on `127.0.0.1:18443`, cgroup held one PID |
| — HTTP helper in a unit | `systemd-run … python3 -m http.server 19090` | active, listener on `127.0.0.1:19090` |
| — stop by name | two `systemctl --user stop` calls | both units inactive, both listeners gone |
| — repeated cleanup | `stop` again (exit 5) then the documented form | nothing changed, still no listener |
| — runtime limit | `RuntimeMaxSec=2` on a unit with a forked child | `failed`/`timeout` within 10 s, no process, no listener |
| — foreign process | a plain background `http.server` in another cgroup | survived our stop with its listener, then closed by its owner |
| — name reuse | start on a failed unit's name, `reset-failed`, start again | refused, then accepted and stopped |
| — several units in one call | one `stop` with two names | both stopped |
| — session close | unit started in one `wsl.exe` session, checked and stopped in a second | still active with the same `MainPID`, stopped cleanly (also with the real Xray) |
| Residue | `systemctl list-units 'task78-*'`, `ss -lntH`, process scan | no self-test unit, no listener on 18443/19090/19091/19095, no leftover probe process |
| Syntax | `sh -n` on the new script | clean |
| Whitespace | `git diff --check` | clean |

The first run of the new self-test failed 14 assertions. All fourteen were defects of
the test itself — a `shift 3` that swallowed the command, a `stop` on an already gone
unit asserted to exit 0, and an expected `inactive` where systemd reports `failed` —
and each was fixed in the test before the recorded run; none of them was a defect of
the mechanism. That run is what the 40 assertions above report.

Not run in this revision, because no file they cover was touched: `router-tier2/selftest.sh`
(device-side helpers unchanged), `verify-configs.sh` and `host-tests.sh` (no template,
no renderer and no binary changed). Their last results stand as recorded in 14.5.

### 15.7. What remains unverified

* System-scope units: unusable here without an interactive password, so only the user
  manager is exercised. If `systemd=true` were dropped from `/etc/wsl.conf`, there
  would be no user manager and Phase 2 would stop at its preflight instead of falling
  back silently.
* `user@1000.service` lifetime: its termination with the last session is documented
  upstream but did not happen in the two measured cases (P11, P12). Either behaviour
  leaves no unmanaged process, but only the measured one is established for this
  instance.
* A WSL restart: transient units live in the manager's memory and disappear with it;
  this was not measured, only the session close.
* The real client against the router, the ARM64 binary on the device and every
  transport: Stage 2B was not run, so all of it stays unverified — the unit mechanism
  itself was exercised with the AMD64 binary on loopback.
* `ss` output on this host was used only as a listener check; a socket in
  `TIME_WAIT` is not a listener and is not treated as one.

### 15.8. Stage 2B was not run

No scenario was executed: no Xray on the device, nothing copied to it, no `prepare.sh`
or `cleanup.sh` run there, no UCI, firewall, routing, DNS, package or service change
on OpenWrt, and no change to Windows Firewall, the Hyper-V firewall, `.wslconfig`, the
WSL2 mode, routes or Happ. The router was not contacted; the network probes of Stage
2A were not repeated. `Router-verified: NO` is unchanged, and Stage 2B remains a
separate decision of the owner.

## 16. Revision 5 — the plan fails closed

Revision 4 moved the WSL2 lifecycle to systemd, but two failure paths in 13.5 were
still advisory: a mandatory helper that did not stay up printed a `FAIL` line and the
sequence went on, and a cleanup was judged by `systemctl stop` returning 0. Both are
corrected here. The mechanism is untouched — still one transient unit per role, still
`systemd-run`/`systemctl` — and the change is in what the plan does with a failure.

### 16.1. A mandatory helper that fails now ends the scenario

Phase 2 used to end its start check with a message:

```sh
systemctl --user is-active --quiet "task78-$TOKEN-$role" || {
  systemctl --user show …
  tail -5 "$log"
  echo "FAIL: unit task78-$TOKEN-$role did not stay up"
}
```

Nothing consumed that message: the block continued with `ss`, and the next phases —
the transfer and every router-side command — ran against a scenario with a dead
helper. The block now defines an abort path before the first unit is created:

| Property | How it is enforced |
|---|---|
| a failed start or a unit that does not stay active ends the scenario | `systemd-run … \|\| scenario_abort "…"` for all three units, and the same function for the `is-active` check of each role |
| no router-side command and no transfer follows | `scenario_abort` ends with `exit`, so the sequence stops before Phase 3 in the same shell |
| the failure status is preserved | the function captures `$?` of the failing command and exits with it, falling back to 1 when it was called with a zero status |
| diagnostics are kept | for each of the three units: `LoadState`, `ActiveState`, `SubState`, `Result`, `ExecMainStatus`, then the last ten lines of its log |
| the scenario is cleaned up | the units `task78-$TOKEN-http`, `-masq` and `-server` are stopped before the exit |
| another scenario is not touched | only unit names built from `$TOKEN` are ever named; a unit of a different token is neither stopped nor read |

`systemd-run` returning non-zero is checked separately and not only through
`is-active`, because a refused creation can leave an older unit of the same name
active: `is-active` would then pass and the run would continue against a stale unit.

### 16.2. Cleanup is verified, not assumed

Phase 6 used to stop the three units, print their `ActiveState`/`ControlGroup` and
declare success. A `stop` that returned 0 was the only evidence, and a helper that
left a child in the cgroup, a listener on the scenario port or a process outside the
unit was not detected. The block now performs four checks and reports success only when
all of them pass:

| # | Check | Evidence |
|---|---|---|
| 1 | no unit of this token is `active`, `activating`, `deactivating` or `reloading` | `systemctl --user show <unit> -p ActiveState --value` |
| 2 | every cgroup of the token is absent or has an empty `cgroup.procs` | `ControlGroup` from `systemctl show`, then `/sys/fs/cgroup$cg/cgroup.procs` |
| 3 | no listener on the scenario's server port or on 19090/19091 | `ss -lntuH "sport = :PORT"` (the documented socket filter, TCP and UDP alike) |
| 4 | no process of the scenario is left | read-only scan of `/proc`: kernel-resolved `exe` equal to the scenario's Xray binary, or a command line of the HTTP/TLS helper; nothing is signalled and no PID is trusted |

If any check fails the block prints the reason, exits 1 and says that the next
scenario must not start; a failing check can therefore not be reported as a completed
cleanup. Repeated cleanup stays a no-op: a unit that has already gone makes
`systemctl stop` exit 5, which the block tolerates and then verifies by state.
`reset-failed` runs only after the checks pass, so a failed cleanup keeps the unit
records for inspection. Units of other tokens are listed for the operator but never
stopped, and their presence does not make this cleanup fail.

**A defect this revision introduced and then removed.** The first version of check 3
read the local address from `ss -lntuH | awk '{print $4}'`. With `-u` the output gains a
transport column (`tcp LISTEN … 127.0.0.1:18443 …`), so column 4 is the send queue and
the check never matched: a stray listener on the scenario port was reported as a clean
cleanup. The test in 16.5 caught it; the column position is gone and the socket filter
does not depend on the output format.

### 16.3. AGENTS.md states the rule

Section 1 gains a subsection, *Prefer platform-native mechanisms*: before proposing a
daemon, manager, supervisor, timer, process lifecycle script, abstraction or dependency,
establish whether the platform or an existing component already provides the mechanism,
check the documentation and the actual capabilities of the versions in use, identify
concrete gaps, and use the existing mechanism when it covers the requirement — building
a custom one only for a named gap, documented before implementation, across OpenWrt,
Linux, WSL2, Xray, build and test infrastructure and development tools, with
availability never mistaken for suitability. Section 7 gains one paragraph immediately
before *Before editing*, requiring that check to be completed before implementation
starts and the specific gap to be stated for a custom solution. No existing rule was
removed, reordered or weakened.

### 16.4. Files changed in this revision

| File | Change | Why |
|---|---|---|
| `AGENTS.md` | §1 subsection and §7 paragraph added | the rule that this task itself followed must be written down once, not rediscovered per task |
| `analysis/78-xray-build-integration.md` | 13.5 Phase 2 and Phase 6 replaced, 15.4 row 8 corrected, section 16 added | the plan must fail closed, and the report must record what is now enforced and how it was tested |

No other file changed: `wsl-units-selftest.sh`, the device helpers, the config
templates, the renderer, `matrix.json` and the binaries are untouched.

### 16.5. Checks run for this revision

The two blocks were **extracted from the report itself** and executed, so the test runs
the documented text and not a copy of it.

| Check | Result |
|---|---|
| T1, mandatory helper fails | blocker on 19090; `systemd-run` accepted all three units, `is-active` failed for `-http`, abort fired with status **3**, the message named the unit, `Result=exit-code`/`ExecMainStatus=1` and the log tail were printed, `-masq` and `-server` were stopped, the command after the abort never ran, a unit of another token stayed active |
| T3, `systemd-run` itself refuses | a unit of this token already existed; the `\|\| scenario_abort` branch fired with **1**, nothing after it ran, the stale unit was stopped, no `sleep` was left |
| T2a, cleanup of running units | exit **0**, `cleanup verified`, all three units not active, cgroups gone |
| T2b, already stopped and repeated cleanup | exit **0** twice more, still `cleanup verified` |
| T2c, listener left behind | stray `http.server` on the scenario port: exit **1**, `FAIL: port 18443 still has a listener`, the step after the block did not run; after removing it, exit **0** |
| T2d, scenario process left behind | unmanaged real `xray run` on the scenario config: exit **1**, `FAIL: process(es) of this scenario are still running`, then exit **0** once it was stopped |
| T2e, another scenario present | another token's unit and an unrelated listener on 19095: exit **0** for this scenario, both left untouched |
| Residue | no `task78-*` unit, ports 18443/19090/19091/19095 free, no test process |
| Syntax and whitespace | `sh -n` on the extracted blocks, `git diff --check` — clean |

Totals: **30 PASS, 0 FAIL** for the block-level run, plus the four T3 assertions.
Everything ran in WSL2 on loopback; the router was not contacted.

### 16.6. What remains limited

* The abort uses `exit`: it stops the sequence when the phases are run as one shell
  session or one script, which is how the plan is written. An operator who pastes only
  the second half of a block has no guard, and nothing in a shell snippet can prevent
  that.
* Check 4 identifies a helper by its command line. A helper started with another
  command line would not be recognised by that scan, but it would still be in the unit's
  cgroup, which check 2 covers.
* The port check needs the scenario's server port and the two helper ports; a listener
  on any other port is not this scenario's and is not examined.
* These are plan-level corrections: they were executed here with stand-in units, the
  real AMD64 binary and a real helper, not on the router and not as Stage 2B.

### 16.7. Stage 2B was not run

No scenario was executed, nothing was copied to the device, no Xray, `prepare.sh` or
`cleanup.sh` ran on the router, and no OpenWrt, UCI, firewall, routing, DNS, package or
service setting was read or changed. Windows Firewall, the Hyper-V firewall,
`.wslconfig`, the WSL2 mode, routes and Happ were not touched, and the Stage 2A network
probes were not repeated. `Router-verified: NO` is unchanged.

## 17. Revision 6 — explicit inputs, scenario-scoped identity, fail-closed state

Three defects of the revision-5 cleanup block are corrected here, all of the same
kind: a check could return an empty answer and the block read that as success.

### 17.1. The scenario port is a validated number

Revision 5 left the literal `"<server port>"` in the port loop. A placeholder is not a
number, and the loop redirected `ss`'s stderr to `/dev/null`, so the check could not
tell a broken filter from a free port: with an unusable filter this `ss` prints its
error on stderr and **still exits 0**, which the loop read as "no listener" (measured:
`ss -lntuH "sport = :abc"` → exit `0`, `Error: "abc" does not look like a port.` on
stderr, nothing on stdout).

The port is now defined once per scenario in Phase 0, as `SERVER_PORT`, validated as a
decimal in 1–65535, and used unchanged by the Phase 2 listener diagnostic and by the
Phase 6 verification. Phase 2 and Phase 6 each validate it again before using it, so
either block is safe to run on its own; a non-numeric or out-of-range value exits
immediately and no unit is created. The block no longer contains a placeholder in the
loop: it reads `SERVER_PORT`, `19090` and `19091`, always all three.

`verify_port` now separates the streams: `ss`'s stderr goes to a temporary file, its
exit status is checked, and any stderr output is a failure. A failed invocation, an
unusable filter and a real listener are three different messages, and none of them can
be mistaken for a free port. `command -v ss` is checked before the loop, and a check
whose temporary file cannot be created fails instead of being skipped. TCP and UDP
stay covered because the same socket filter is applied to both families.

### 17.2. The Xray process is identified by the scenario

Revision 5 attributed every process whose resolved executable was the shared AMD64
binary. Two scenarios use the same binary, and any unrelated `xray` process would have
been reported as this scenario's — and, worse, would have failed a cleanup that had
actually succeeded.

The identity is now the pair: the kernel-resolved executable **and** this scenario's
own config path as one whole argument of the command line. The command line is read
NUL-separated and matched with `grep -qxF` against `$WORK/configs/server/<scenario>.json`,
so another scenario, which runs the same binary with another config, is not attributed
here. The scan is read-only: nothing is signalled and no PID is taken on trust.

A process that carries this scenario's config but is not the Xray binary (a wrapper, a
copy, something else started with the path) cannot be attributed either way. That is
reported as `identity unverified` and fails the cleanup rather than being ignored, and
a process whose command line cannot be read while it runs the binary fails the same
way. The cgroup verification of the three helper units is unchanged.

### 17.3. systemd state is read fail-closed

Revision 5 called `systemctl show … --value` with `2>/dev/null` and treated an empty
result as "nothing left". A bus failure, a permission problem or a malformed answer
would have looked exactly like a clean unit.

`verify_unit` now runs one `systemctl show` per unit with stdout and stderr captured,
and checks its exit status before parsing. `LoadState` and `ActiveState` must both be
present; a missing field is a failure. `LoadState=not-found` is the only accepted form
of absence, and it is what systemd really reports for a unit that does not exist (exit
0, `LoadState=not-found`, `ActiveState=inactive`, empty `ControlGroup` — measured, and
asserted by the self-test). A loaded unit must be `inactive` or `failed`; `active`,
`activating`, `deactivating`, `reloading` or any value this plan does not expect fails.
A non-empty `ControlGroup` must resolve to a readable `cgroup.procs` with no process in
it; an unreadable file, an unreadable directory or an empty answer from a failed read is
a failure, never an empty cgroup.

The block reads the cgroup root as `${CGROUP_ROOT:-/sys/fs/cgroup}`. The plan never
sets it; the self-test does, because a `cgroup.procs` cannot be made unreadable without
root and that branch has to be exercised somewhere.

### 17.4. Files changed in this revision

| File | Change | Why |
|---|---|---|
| `analysis/78-xray-build-integration.md` | 13.5 Phase 0, Phase 2 and Phase 6 replaced; header note updated; section 17 added | the plan must check its inputs instead of trusting a placeholder and must not read an empty answer as success |
| `tools/xray/wsl-cleanup-selftest.sh` | **new** | the Phase 6 block is extracted from the report and exercised against prepared units, broken `ss`/`systemctl` stand-ins, and both a scenario's own and another scenario's Xray |
| `tools/xray/README.md` | one sentence on the new self-test | the helper list must name it |

Nothing else changed: the systemd architecture, the abort path of revision 5, AGENTS.md,
`wsl-units-selftest.sh`, the device helpers, config templates, renderer, `matrix.json`
and the binaries are untouched.

### 17.5. Checks run for this revision

`sh tools/xray/wsl-cleanup-selftest.sh` — **43 PASS, 0 FAIL**, exit 0. The script
extracts the Phase 6 fence from the report, substitutes the token, the work directory,
the scenario, its port and the binary path, verifies that no placeholder survived,
runs `sh -n` on the result and then executes that exact text in each case.

| Case | What was prepared | Result |
|---|---|---|
| C1/C8 | no unit, no listener; an absent unit confirmed as `LoadState=not-found` | exit 0, `cleanup verified` |
| C2 | TCP listener on the scenario port | exit 1, `port 18443 still has a listener` |
| C3 | UDP listener on the same port | exit 1, same message |
| C4 | `ss` shim that fails | exit 1, `ss could not check port` |
| C5 | the scenario's own `xray run -c …/<scenario>.json` | exit 1, `the Xray process of this scenario is still running` |
| C6 | another scenario's `xray run` with the same binary | exit 0 — not attributed to this token |
| C7 | `sh -c 'sleep 60' <scenario config>` (config, wrong executable) | exit 1, `identity unverified` |
| C9 | `systemctl` shim whose `show` fails | exit 1, `systemctl show … exited 1` |
| C10 | `systemctl` shim returning only `LoadState=loaded` | exit 1, `returned no LoadState/ActiveState` |
| C11 | `ControlGroup` pointing at a `cgroup.procs` with mode 000 | exit 1, `is not readable` |
| C12 | three running units, then a second run | exit 0 twice, all units inactive |
| C13 | another token's unit and an unrelated listener on 19095 | exit 0 for this token, both left untouched |
| Residue | — | no `task78-*` unit, ports 18443/19090/19091/19095 free |

The Phase 2 block was checked separately, because it changed too: a non-numeric
`SERVER_PORT` is refused before any unit is created (exit 1, `is not a decimal port`,
no unit listed), and a helper that cannot bind still aborts the scenario (exit 3,
`is not active`, the other two units stopped, the command after the block not run).
`sh -n` on the new script and on the extracted block, and `git diff --check`, are clean.

### 17.6. What remains limited

* The self-test needs the AMD64 binary and the rendered server configs; without them it
  stops with a message instead of reporting a pass, but it cannot then check the
  process cases.
* The process scan is same-user: a process outside this user's `/proc` permissions is
  not examined. For an Xray owned by root the scan would not see it and the cgroup check
  would not cover it either; the plan runs the helpers as this user.
* A process can exit between the `readlink` and the `cmdline` read; that is treated as
  "gone" only when the command line is unreadable as well, which is the behaviour of a
  process that no longer exists.
* The port check covers the scenario's own server port and the two helper ports, not
  every port on the host. A helper that bound another port would be caught by its unit's
  cgroup, not here.
* `CGROUP_ROOT` exists so that the unreadable-cgroup branch can be tested; a real run
  uses `/sys/fs/cgroup` and never sets it.
* All of this ran in WSL2 on loopback. Nothing was executed on the router.

### 17.7. Stage 2B was not run

No scenario was executed, nothing was copied to the device, no Xray, `prepare.sh` or
`cleanup.sh` ran on the router, and no OpenWrt, UCI, firewall, routing, DNS, package or
service setting was read or changed. Windows Firewall, the Hyper-V firewall,
`.wslconfig`, the WSL2 mode, routes and Happ were not touched, and the Stage 2A network
probes were not repeated. `Router-verified: NO` is unchanged.

## 18. Stage 2A acceptance

Recorded on the owner's instruction, after the implementation in this branch and the
independent review of it (corrections in 10 through 17). This section records a status;
it adds no measurement, changes no implementation and re-runs nothing.

Head of `task-78-stage-2a-preflight` at the time of this record:
`e2e2d8e63ca3bbecf151af583244217bfecbbd39`, on base
`45484145bda7f8fec2073ec67287fe6d64a2c286`.

| Item | Status |
|---|---|
| Stage 2A preflight | **accepted** |
| Host verification — WSL2 and loopback: rendered configs, config tests, host-to-host transfers, observatory call, unit lifecycle, fail-closed cleanup block | **passed**, with the results as recorded in 12.6, 13.6, 14.5, 15.6, 16.5 and 17.5 |
| Router → WSL2 TCP/UDP path | **passed as previously recorded** in 12.3: the TCP transfer over the router → WSL2 path and the UDP probes on the test port, with the limits stated there (port 53 did not reach, and Windows → WSL2 TCP is the separately recorded open point that this path does not use) |
| Router verification of Xray | **not performed** — `Router-verified: NO`. No Xray ran on the device, no ARM64 binary was executed there, and no router setting was read or changed |
| Stage 2B | **not executed**; it needs a separate owner authorization, and this acceptance is not that authorization |

What the acceptance covers, and what it does not: it covers the Stage 2A preflight and the
Stage 2B plan as written, at the status levels of `AGENTS.md` §7 —
*documented*, *implemented*, *build passed* and *verified in the test environment* (WSL2
and loopback). It does not raise anything to *verified on target router*: the ARM64
binary has never run on the device, and no transport has been exercised through it. The
release gates of `analysis/23-test-plan.md` — Test Build → procd Integration Test → test
operation → owner decision → Release Candidate → owner approval — are unaffected and none
of them is satisfied by this record.

## 19. Stage 2B — the router run (executed)

Status of this section: **verified on target router** for the seven scenarios
below, through a SOCKS client that ran on the device and a server that ran in
WSL2. It is not a statement about the device's WAN path, about procd, about
interception or about any transport that is not in the table.

Run date 2026-12-06, branch `task-78-stage-2b-router-run` from
`main` `1f3f364da739df6412d64a6747808312e2c411c5`.

### 19.1 Environment as verified before the run

| Item | Measured |
|---|---|
| Device | Xiaomi AX3000T, `aarch64`, OpenWrt `25.12.6 r33311-981c978eff`, Linux `6.12.112`, `mediatek/filogic` |
| Boot id before / after | `31cbfd90-db27-4603-a4d3-a26342d1db37` both times — no reboot |
| Uptime | 936 227 s before, 1 039 981 s after, monotonic |
| `/tmp` free, `MemAvailable` | 119 148 kB and 116–120 MB before the run |
| Tools required on the device | `curl`, `sha256sum`, `jsonfilter`, `hexdump`, `find`, `netstat`, `timeout`, `setsid` — all present |
| Existing `xray` processes | none |
| Test ports | all free |
| WSL2 server address | `eth2 192.168.1.132/24`, re-checked before every scenario |
| ARM64 binary | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`, 30 015 648 bytes |
| Payload (`payload.bin`, WSL2 only) | 1 048 576 bytes, `12d9e67b4f0b0852b2fb420a26018649ffce47bd4da3712ff882cd93754e0f92` |
| Config tests | 23 PASS, 0 FAIL, 0 SKIP on configs rendered for this address |

### 19.2 The sequence actually executed

Phases 0–6 of 13.5, one scenario at a time, driven by `tools/xray/stage2b`
(19.5). For every scenario: device preflight (no `xray`, memory, `/tmp`, ports,
no leftovers), server helpers as three transient units with an active check,
`scp -O` of the five files with a SHA-256 comparison on the device, explicit
modes, `plan.txt` with a decision reference, `prepare.sh`, the client started as
`setsid timeout -s TERM 180 <absolute binary> run -c <absolute config>` with its
PID recorded and its `exe` verified, the SOCKS data check, `cleanup.sh` on the
device and the fail-closed verification of the WSL2 side.

### 19.3 Results

Each row is one 1 MiB transfer fetched with `curl --socks5-hostname` from the
device's loopback SOCKS port through the tunnel to the WSL2 helper on
`127.0.0.1:19090`; every download matched the payload SHA-256.

| Scenario | Server port | Transport | SOCKS | HTTP | Bytes | Total | Throughput | Client RSS | Threads |
|---|---|---|---|---|---|---|---|---|---|
| vless-reality-xhttp | 18443 | TCP | 10801 | 200 | 1 048 576 | 0.165 s | 6.37 MB/s | 29 520 kB | 8 |
| vless-reality-tcp-vision | 18444 | TCP | 10802 | 200 | 1 048 576 | 0.140 s | 7.54 MB/s | 28 600 kB | 7 |
| vless-tls-xhttp | 18445 | TCP | 10803 | 200 | 1 048 576 | 0.184 s | 5.70 MB/s | 30 904 kB | 8 |
| vless-grpc-tls | 18446 | TCP | 10804 | 200 | 1 048 576 | 0.176 s | 5.97 MB/s | 31 792 kB | 8 |
| vmess-ws-tls | 18447 | TCP | 10805 | 200 | 1 048 576 | 0.165 s | 6.36 MB/s | 30 260 kB | 8 |
| trojan-tls | 18448 | TCP | 10806 | 200 | 1 048 576 | 0.162 s | 6.47 MB/s | 29 596 kB | 8 |
| hysteria2 (QUIC) | 18449 | UDP | 10807 | 200 | 1 048 576 | 0.183 s | 5.74 MB/s | 31 264 kB | 8 |

`connect` was 0.0005–0.0008 s in every row, so the total is essentially the
transfer itself. The throughput is the LAN path between the device and WSL2; it
is not a measurement of the device's WAN throughput and no such claim is made.

Cleanup verified after every scenario on both sides: no unit, cgroup, listener or
scenario Xray in WSL2 (`WSL_CLEANUP=OK`), and on the device no test directory, no
PID record, no test listener, no `xray` process and no leftover `/tmp` file
(`residual_paths=0`, `test_listeners=0`, `xray_processes=0`).

### 19.4 Device state around the run

Before and after the seven scenarios the same read-only survey was captured
(`boot_id`, interfaces, `ubus` WAN status, `nft list ruleset` line count, routes
in all tables, `ip rule`, resolv.conf servers, a resolver query against `127.0.0.1`,
`ping 1.1.1.1` and an HTTPS 204 check). After stripping digits, the two captures
are byte-identical: WAN `up` on `pppoe-wan`, DNS answering, direct internet
`http_code=204`, one `inet fw4` table with 157 lines, the same three `ip rule`
entries and the same routes.

The external monitor ran for the whole session as a WSL2 transient unit: ICMP and
a TCP connect to port 22 every 5 s, plus a 25 s SSH sample of `boot_id`, uptime,
load, `MemAvailable`, WAN state, a ping from the device and a query against its own
resolver, plus a `logread` snapshot every ~60 s. It recorded no
`CHANGE`, no `REBOOT` and no failed sample.

The resources the run created on the device were `/tmp/xray.task78`,
`/tmp/client.json`, `/tmp/prepare.sh`, `/tmp/cleanup.sh`,
`/tmp/plan-template.txt`, the generated `/tmp/plan.txt`, `/tmp/task78-<token>/`
(the binary, the client config, `plan.txt` and the ownership marker) and
`/tmp/task78dl-<token>.pid`, `.client.log`, `.bin`. All of them are removed; no
UCI, firewall, routing, DNS, package or service setting was read for change or
modified, and nothing was installed.

### 19.5 Tooling added for the run

`tools/xray/stage2b/` — `stage2b.sh` (orchestrator, Windows), `wsl-side.sh`
(phases 0/2/6 in WSL2) and `monitor.sh` (the external observer), documented in its
README. Three environment facts had to be handled before the scenarios could run,
and each is a real property of the environments rather than a test detail:

* the Windows working tree has CRLF, and BusyBox `sh` on the device rejected the
  first line of `prepare.sh`; the helpers are staged from the WSL2 clone;
* `wsl.exe` rewrites Unix-looking arguments, so a WSL2 path converted through
  `wslpath` came back as `/mnt/c/home/...`; paths that cross the boundary are now
  built explicitly and the payload is staged into a shared directory;
* WSL2 shuts the distribution down when its last session ends, which also ends a
  transient unit; the run keeps one session open for its duration.

### 19.6 What this run does not establish

* The client bound `127.0.0.1` only; no interception was configured, `tproxy` was
  not exercised, and no firewall, routing or DNS rule was created or changed.
* The client ran as a plain process under `setsid timeout`, not under procd: no
  service integration, no restart behaviour and no supervision were tested.
* Only one 1 MiB transfer per scenario, one run each; no repetition, no
  long-lived load, no concurrency.
* `hysteria2` was verified as QUIC between the device and WSL2 on port 18449 only.
* No statement about the device's WAN throughput, about IPv6, or about any
  scenario outside the seven above.
* The monitor's 30 s SSH sample did not coincide with any scenario's ~15 s client
  process, so its `xray=` field stayed `no` throughout; what it did observe
  continuously was reachability and the device's WAN, DNS, memory and load.
* Diagnostics for this run live on the build host at
  `/home/user/work/task78-stage2b` (`monitor.log`, `logs/logread-*.log`,
  `logs/run.log`, `host/`); they are not repository content.
## 20. Stage 2B — stop conditions and the recovery path (correction)

Stage 2B (§19) was executed with tooling that recorded its observations but did not
act on all of them, and whose cleanup could be skipped by a failure between two
cleanup steps. This section states the three defects, what replaced them, and what
was and was not verified. No scenario was re-run: §19 is still the only record of
the seven scenarios on the device.

### 20.1 The three defects

* **The monitor observed stop conditions and only logged them.** `monitor.sh` wrote
  `CHANGE` lines for a lost reachability, a WAN state change, a failing DNS query
  or a failing SSH sample, and it wrote `REBOOT-DETECTED` only for a boot-ID
  change. The orchestrator read a heartbeat file written every 5 s — including the
  iterations whose control cycle had failed — and the reboot sentinel. A fresh
  heartbeat therefore proved only that the loop was alive, not that the router was
  healthy, and the run continued through a loss of WAN or of the management path.
* **`cmd_cleanup_device()` called `die()`.** A failed device cleanup terminated the
  whole process, so the WSL2 units were never stopped, the recovery never finished
  and its result was never recorded.
* **Failures between the phases bypassed the cleanup.** Every phase failure called
  `cmd_recover` and then `die`, but a checksum mismatch after the WSL2 units had
  started returned a bare `die` before any cleanup, and `cmd_recover` itself could
  exit through one of the same `die` paths.

### 20.2 The monitor status contract

`monitor.sh` now publishes `monitor.status` — key/value, replaced atomically every
iteration — and the orchestrator decides on it, not on the heartbeat:

```text
ts, iter, state, reason, since, ping, ping_streak, ssh22, ssh_streak,
sample, sample_age, sample_fail_streak, boot, wan_up, wanping, dns, xray
```

* `state=ok` only when a control cycle succeeded and `sample_age` is within
  `SAMPLE_MAX_AGE` (`SAMPLE_EVERY * INTERVAL * 3`, 90 s with the documented
  values);
* `state=unknown` when no cycle has succeeded or the last one is older than that:
  the monitor cannot vouch for the router, and the orchestrator refuses to continue
  rather than proceed in an unknown state;
* `state=critical` with the first `reason` latched: `icmp-loss`, `ssh-loss`,
  `ssh-sample-failed`, `wan-down`, `wan-ping-failed`, `dns-failed`, `reboot`.

Thresholds separate a transient loss from a real one: ICMP and the TCP connect to
the SSH port each need `PING_FAIL_LIMIT` / `SSH_FAIL_LIMIT` consecutive failures
(3, i.e. 15 s) before they are critical, so one missed reply with the management
path intact does not abort a run (§8). WAN, the direct ping and DNS are reported on
the first observation, because they are not packet-loss artefacts. A critical event
latches, so a transient recovery cannot make a session that already lost control
look healthy again.

The orchestrator checks the monitor before the scenario, after the device
preflight, after the WSL2 units start, after the transfer, after the client starts
and after the data check. It requires a fresh status, an active monitor unit, an
absent reboot sentinel, `state=ok`, `reason=none` and a successful control cycle
within `MONITOR_SAMPLE_MAX_AGE` (150 s). `monitor-start` no longer reports success
until such a status exists, so a monitor that cannot see the router stops the
session at its start.

### 20.3 The recovery contract

`stage2b.sh` now has two exit paths and no third:

* `die` — only before the first temporary resource (usage, a stale preflight
  record, a monitor that cannot vouch for the router). Nothing has to be cleaned
  up.
* `abort_run` — every failure from the moment the WSL2 units are requested
  (`RESOURCES=1`, set before `systemd-run` because a start can fail after creating
  a unit). It runs the single recovery path and exits 2 when the recovery verified
  and 3 when it did not.

The recovery performs its steps in a fixed order, each with its own result, and no
step can skip the next:

1. device cleanup (`cmd_cleanup_device`, returns a status, never exits);
2. WSL2 unit stop (`wsl_stop`, returns a status, never exits);
3. the recovery report: body, verdict, then the copy to the WSL2 diagnostics
   directory;
4. a verdict computed from the three recorded results —
   `ok` or `incomplete:device,wsl2,diagnostics`.

A cleanup already attempted in the same run is not retried, so an unreachable
router is contacted once for the cleanup and once for a read-only residue probe,
and the report then states that the remote cleanup is unconfirmed instead of
retrying blindly. The recovery runs at most once per invocation; a second call
returns the recorded status. An explicit `recover TOKEN SCENARIO PORT` is the same
path in a new process, so it verifies an already clean token again and reports
`ok`. `SIGINT`/`SIGTERM` take the same path, and a second signal does not interrupt
the cleanup the first one started.

The report is written whatever the other steps returned, and a failed write or copy
sets `diagnostics=failed` and makes the recovery incomplete: the diagnostics are
never reported as saved when the write failed. It contains the abort reason, the
last monitor status and control cycle, the critical events, both cleanup results,
the residue found on each side and the transcript tail.

### 20.4 Destruction limits unchanged

No new destructive operation was added. The device side is still `cleanup.sh`, with
its ownership marker, kernel-resolved `exe` and start-time guard; the WSL2 side is
still `systemctl --user stop` on this token's units followed by a fail-closed
verification of units, cgroups, ports and the scenario-scoped Xray identity.
Neither script carries a `kill`, `pkill`, `killall` or `rm -rf` of its own — the
self-test checks that — so an unidentified process or an unknown file cannot be
reached by the new code.

### 20.5 Verification

`tools/xray/stage2b/selftest.sh` drives the real `monitor.sh` and the real
`stage2b.sh` functions on the build host. Only the environment is substituted:
`ping`, the SSH client, `scp` and `wsl.exe` are stand-ins on `PATH`, the router's
SSH port is a loopback listener, and every path is a temporary directory. It covers
the monitor stop conditions (SSH loss, WAN, DNS, direct ping, reboot, failing
control cycles, a stale cycle, a single ICMP miss that must not abort), the
orchestrator gate (fresh heartbeat with a critical or failed cycle, stale status,
missing status, inactive unit, reboot sentinel), and the recovery path (a checksum
mismatch after the units started, a failed transfer, a failed device cleanup that
still stops the units, a failed WSL2 stop that still saves the diagnostics, a
failed diagnostics copy, an unreachable router with bounded attempts, a foreign
process and file left untouched, an idempotent repeated recovery, and the
single-execution guard). No router is contacted, no Xray process is started and no
systemd unit is created by the test.

### 20.6 What this does not establish

* The seven scenarios were not repeated: §19 remains the only evidence that they
  pass, and this correction changes no configuration, port or protocol.
* The monitor's thresholds were exercised against the stand-ins and a loopback
  listener, not against a real 15 s scenario on the device. Whether a real Wi-Fi
  hiccup stays below three consecutive ICMP misses is not measured.
* The `unknown` state is reported and refused; no automatic pause-and-resume exists
  and none was added.
* The recovery was not exercised against a device that is unreachable *and* whose
  WSL2 side is unavailable at the same time; the two failures are tested
  separately.

### 20.7 Follow-up: repeated signals and control-cycle completeness

A later review found two more defects in this tooling. Both were corrected in the
same branch, without changing the architecture, the protocol configurations, the
binaries or the results of the seven scenarios.

**A repeated SIGINT/SIGTERM could end the process inside the recovery.** The signal
handler tested `RECOVERY_DONE` and exited 130 when it was set, so a second signal
could land between two cleanup steps: after the device had been cleaned, before the
units were stopped and the report was copied. The handler now sets `INT`/`TERM` to
ignore as its first statement, and `abort_run`, `recover_all` and `cmd_recover` do
the same before they perform any step. From the decision to recover onwards the
disposition is "ignore", so the kernel discards later signals before any handler can
run; the process always completes the fixed order device -> units -> report and
exits 2 or 3. The recovery is still entered at most once (`RECOVERY_DONE` is
unchanged), and the order, the independent results and the verdict are unchanged.

**A control cycle counted as successful without all mandatory indicators.** Only a
non-empty `boot` was required, so a truncated or malformed sample could publish
`state=ok` while `wan_up`, `wanping` or `dns` were missing. A cycle now counts only
when `boot` is a UUID in the exact 8-4-4-4-12 hexadecimal form (`boot_id_ok` rejects a
run of dashes, a dash in the wrong position or a missing group), `wan_up` is `0` or
`1`, and `wanping` and `dns` are `yes` or `no`. Anything else — absent, empty, out of
range — is `sample=failed`: the published values become `-`, `state` stays `unknown`,
and `SAMPLE_FAIL_LIMIT` consecutive such cycles remain the stop condition. Missing
data is never turned into `wan-down`, `wan-ping-failed` or `dns-failed`; those remain
reserved for a confirmed value. The ICMP/SSH thresholds, the latched `reason` and the
file format are unchanged, and the orchestrator still refuses `unknown` and
`critical`.

Verification: `tools/xray/stage2b/selftest.sh` now runs 53 checks, all passing — fifteen
control-cycle completeness cases (each mandatory field absent, empty and malformed,
the complete cycle, and the `-` publication), the `unknown` gate, a SIGINT and a
SIGTERM during a running recovery (all three cleanup steps verified, units stopped
once, report copied, exit 2), and an explicit recovery signalled at its start, in
the middle and at its end (status ok, exit 0). The signal tests run the orchestrator
through `env --default-signal=INT --default-signal=TERM`, because a background job
of a non-interactive shell inherits `INT` as ignored and the test would otherwise
prove nothing. The boot-id check itself was executed under both `dash` and `bash` with
identical results on a valid UUID, a run of dashes, a shifted dash, a trailing suffix, a
non-hexadecimal character and an empty value.

Still not established: the signal window was exercised against the stand-ins, not
during a real run against the device, and the monitor thresholds remain unmeasured on
real hardware.
