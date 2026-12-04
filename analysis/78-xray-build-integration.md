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
**not** a statement that VPN Manager v1 supports them; v1 keeps the approved VLESS,
VMess and Trojan scope (`analysis/22`). `hysteria2://` / `hy2://` import is
explicitly not implemented or tested here.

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
