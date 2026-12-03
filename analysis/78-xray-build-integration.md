# Document 78. Xray build integration and two-stage verification

Status: **Stage 1 complete — `Build-verified` and `Host-verified`. Stage 2
`BLOCKED` pending an owner decision on the Windows/WSL2 network path.**
Date: 2026-12-03.
Branch: `task-78-xray-build-integration`, based on `main`
`c34cea15202f06fa5e46fb43cb10b9ab3aef01a1`.
Scope: build the approved full upstream Xray for two architectures and verify the
Xray engine without the router. Xray Manager, subscription import, the config
compiler, network policy and APK packaging are **not** part of this document.

Status vocabulary is kept separate, as required by `AGENTS.md` §7:

| Level | Result | What it covers |
|---|---|---|
| `Build-verified` | **yes** | ARM64 and AMD64 built reproducibly from one pinned tree, provenance and static checks recorded |
| `Host-verified` | **yes** | AMD64 client ↔ server transfers through the built binary, configuration matrix, `ObservatoryService` call |
| `Router-verified` | **no — BLOCKED** | No process was ever run on the AX3000T; the reason is technical, not a test failure |

`Router-verified` is not implied by anything below.

---

## 1. Pinned upstream and provenance

| Item | Value |
|---|---|
| Repository | `https://github.com/XTLS/Xray-core` |
| Tag | `v26.11.9` |
| Commit | `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` |
| Tag → commit | verified with `git ls-remote refs/tags/v26.11.9` |
| Commit signature | GitHub API reports `verified: true`, `reason: valid`; **no local GPG verification** (public key unavailable), so the provenance claim is limited to that API statement |
| Source archive | `Xray-core-v26.11.9.tar.gz`, 1 318 102 bytes |
| Archive SHA-256 | `d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d` |
| Compare with `analysis/73` | **matches** the value recorded there |
| Registry | standard full `main/distro/all`, unmodified |

The archive SHA-256 was computed locally when the source was first pinned in
`analysis/73` and was recomputed here. Upstream publishes no checksum for that
source archive, so it is **not** an official upstream checksum; it is a local
reproducibility control. A mismatch is a hard stop in
`tools/xray/fetch-upstream.sh`; the pinned value is never replaced automatically.

No release binary, no `xray-core` feed package, no fork, no local patch, no
custom registry and no feature-removal patch was used at any point.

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

The ARM64 binary is a static, stripped aarch64 ELF: it has no dynamic loader and
no external runtime library dependency, so the musl version of the target
firmware is not a runtime prerequisite for it. It was **not** executed: running it
would require emulation, which this task does not include.

Presence of the full registry is evidenced by the build (`main/distro/all`
imported, no tags, no patch) and by the functional matrix in §5: VMess, Trojan,
Shadowsocks, WireGuard, SOCKS, HTTP, Hysteria and the TPROXY inbound all load and
five of them carry real traffic.

### 3.1. Reproducibility

A second build was produced in a clean directory from a freshly extracted copy of
the same archive (`tools/xray/repro-check.sh`):

| Target | First build | Clean rebuild | Result |
|---|---|---|---|
| openwrt-arm64 | `1d2987a9…1a54ca` | `1d2987a9…1a54ca` | byte-identical |
| wsl2-amd64 | `a16afe3a…000771` | `a16afe3a…000771` | byte-identical |

Commands, toolchain, environment variables and both checksums are recorded in
`tools/xray/manifest.json`.

---

## 4. Configuration matrix

Every scenario has its own minimal config; all listeners bind `127.0.0.1`. Each
config was validated with the real built binary:

```
xray run -test -c <path>
```

22 configs, **22 PASS, 0 FAIL**. Validation is configuration acceptance only — it
is not evidence of a working connection.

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
| TPROXY components (`dokodemo-door` + `sockopt.tproxy`) | single config | PASS | not applicable |
| `ObservatoryService` + `api.listen` | single config | PASS | see §6 |

Notes on the extra capabilities: Shadowsocks, WireGuard, SOCKS, HTTP and
Hysteria2 exist in the full upstream build and their configurations load. That is
**not** a statement that VPN Manager v1 supports them; v1 keeps the approved VLESS,
VMess and Trojan scope (`analysis/22`). `hysteria2://` / `hy2://` import is
explicitly not implemented or tested here.

The TPROXY config is a syntax/module check only. No nftables table, `ip rule`,
`ip route`, `fwmark` or interface was created, and no traffic was redirected.

---

## 5. Host-to-host verification (AMD64)

Topology, entirely inside WSL2 and entirely on loopback:

```
curl → socks5h://127.0.0.1:<socks> → Xray client → Xray server → 127.0.0.1:19090 (HTTP test server)
```

A 4 MiB random payload was fetched three times per scenario and compared by
SHA-256 with the served file. No LAN/WAN listener existed, no external address was
used, no real subscription or credential was involved.

| Scenario | Runs | Bytes | SHA-256 match | Time (run 1 / 2 / 3) |
|---|---|---|---|---|
| VLESS + REALITY + XHTTP | 3/3 | 4 194 304 each | yes | 5.588 s / 0.029 s / 0.059 s |
| VLESS + REALITY + RAW/TCP + Vision | 3/3 | 4 194 304 each | yes | 5.405 s / 0.011 s / 0.014 s |
| VLESS + TLS + XHTTP | 3/3 | 4 194 304 each | yes | 0.041 s / 0.025 s / 0.036 s |
| VLESS + gRPC + TLS | 3/3 | 4 194 304 each | yes | 0.040 s / 0.026 s / 0.020 s |
| VMess + WebSocket + TLS | 3/3 | 4 194 304 each | yes | 0.027 s / 0.021 s / 0.027 s |
| Trojan + TLS | 3/3 | 4 194 304 each | yes | 0.019 s / 0.014 s / 0.019 s |
| Hysteria v2 over UDP/QUIC | 3/3 | 4 194 304 each | yes | 0.042 s / 0.028 s / 0.032 s |

All transfers returned HTTP 200. After each scenario both test processes were
signalled by PID and verified gone; no leftover process or listener remained.

Honest reading of the numbers:

* Throughput of 70 000–360 000 KiB/s is loopback memory bandwidth, not a network
  measurement. It says the tunnel works, not how fast the product will be.
* The ~5.4–5.6 s first run of the two REALITY scenarios is first-tunnel setup
  inside this environment (REALITY plus uTLS plus first XHTTP session); the
  following runs of the same scenario took 11–59 ms. This is a local observation,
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
introduced. Real call result:

```json
{
  "status": [
    {
      "outbound_tag": "probe-target",
      "alive": true,
      "delay_ms": 106,
      "last_error_reason": "",
      "last_seen_time": 1796328355,
      "last_try_time": 1796328355,
      "health_ping_all": 0
    }
  ]
}
```

So the service is registered, the `ObservatoryService` gRPC method answers, and
the response carries the expected fields and a real measurement.

Limitations: the probe target is a local HTTP server, not a real VLESS server, and
nothing was run on ARM64. **No ARM64 runtime claim is made** for
`ObservatoryService` or for any other Xray behaviour.

---

## 7. Stage 2 (AX3000T) — read-only preflight and BLOCKED status

Status: **BLOCKED**. No connection was made to the router and no device action
was performed.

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
3. Before copying: check free space in `/tmp`, available RAM, absence of a
   same-name directory, and absence of any running `xray`; if an Xray process is
   found, stop and report instead of touching it.
4. Each process is identified by PID, executable path, command line, start time
   and the test token before being signalled. `killall xray`, bulk `/tmp`
   deletion and touching unknown processes remain forbidden.
5. After the run: targeted cleanup of the created processes and directory, then a
   check that both are gone.

`tools/xray/router-tier2/prepare.sh` and `cleanup.sh` implement these client-side
rules and refuse to run without an owner-approved plan file. They were syntax
checked only and have never been executed on a device.

---

## 8. Artifacts added to the repository

| Path | Purpose |
|---|---|
| `tools/xray/upstream.lock.json` | pinned tag, commit, archive checksum, SDK checksum, toolchain, flags |
| `tools/xray/fetch-upstream.sh` | verify tag→commit and archive checksum, extract |
| `tools/xray/build.sh` | build both targets from one tree, pinned flags |
| `tools/xray/repro-check.sh` | rebuild in a clean directory and compare checksums |
| `tools/xray/verify-static.sh` | ELF, linkage, metadata, size, SHA-256 |
| `tools/xray/verify-configs.sh` | `xray run -test` over every rendered config |
| `tools/xray/render-configs.py` | materialise configs with locally generated secrets |
| `tools/xray/configs/*.json` | loopback-only templates, no secrets |
| `tools/xray/host-tests.sh` | real loopback client ↔ server transfers with checksums |
| `tools/xray/observatory-check.sh` | real `GetOutboundStatus` call |
| `tools/xray/testdata/observatory-client/main.go` | gRPC client on the upstream stubs |
| `tools/xray/testdata/tls-masquerade.py` | loopback TLS destination for REALITY |
| `tools/xray/router-tier2/{prepare,cleanup}.sh` | guarded stage-2 helpers, never executed |
| `tools/xray/manifest.json` | machine-readable record of §1–§3 |
| `analysis/78-xray-build-integration.md` | this report |

Not committed, by design: the Xray binaries, the source archive, generated
secrets, TLS keys/certificates, logs and the work directory.

---

## 9. What is verified and what is not

Verified (`Build-verified`): pinned provenance, archive checksum, both binaries
built from one tree with the approved flags, static properties, byte-identical
rebuild.

Verified (`Host-verified`, AMD64 only): 22/22 configurations accepted; real
transfers with checksum equality for VLESS+REALITY+XHTTP, VLESS+REALITY+TCP+Vision,
VLESS+TLS+XHTTP, VLESS+gRPC+TLS, VMess+WS+TLS, Trojan+TLS and Hysteria v2 over
QUIC; real `ObservatoryService.GetOutboundStatus` response; clean process teardown.

Not verified:

* any ARM64 execution — the target binary was never run, on the router or under
  emulation;
* `ObservatoryService` on the target build;
* real interoperability with a server outside this machine (all tests are in-process
  on loopback);
* TPROXY behaviour — only module/syntax presence;
* SOCKS5 UDP association;
* Hysteria v2 against a third-party implementation;
* performance, RSS and CPU on the AX3000T;
* Stage 2 in any form.

No document, build or host test raises the Xray runtime status beyond
`Build-verified`/`Host-verified`; the router level remains untouched.
