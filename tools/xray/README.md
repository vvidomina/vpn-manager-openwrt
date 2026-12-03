# Xray build and verification tooling (Task 78)

Reproducible build of the approved full upstream Xray for two architectures and
the loopback-only verification performed in Task 78. This directory contains no
binaries, no upstream sources, no generated keys and no logs.

Pinned values live in `upstream.lock.json`: upstream tag `v26.11.9`, commit
`676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, source-archive SHA-256, the standard
`main/distro/all` registry, Go `1.27.4` and the flag set
`CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags "-s -w"`.

The archive SHA-256 was computed locally when the source was pinned. It is not an
upstream-published checksum, and `fetch-upstream.sh` refuses to build when the
downloaded archive does not match it.

## Work directory

Every artifact goes into a temporary work directory outside the repository
(default `~/work/task78-work`, override with `WORK_DIR`):

```text
task78-work/
├── source/Xray-core/         extracted upstream tree
├── build/openwrt-arm64/xray  target binary
├── build/wsl2-amd64/xray     host test binary (never shipped)
├── configs/{server,client}/  rendered test configs (generated secrets)
├── secrets/                  locally generated TLS key/certificate
├── tests/                    scratch payloads and the observatory client
├── logs/                     command output and per-scenario logs
└── manifests/                static-verification output
```

Nothing from this directory is committed.

## Order of operations (WSL2 Ubuntu 24.04)

```sh
tools/xray/fetch-upstream.sh          # tag -> commit, archive SHA-256, extraction
tools/xray/build.sh                   # both targets from the same tree
tools/xray/verify-static.sh           # ELF, linkage, metadata, size, SHA-256
tools/xray/render-configs.py --work-dir ~/work/task78-work \
    --xray ~/work/task78-work/build/wsl2-amd64/xray --templates tools/xray/configs
tools/xray/verify-configs.sh          # `xray run -test -c` for every config
tools/xray/host-tests.sh              # real loopback client <-> server transfers
tools/xray/observatory-check.sh       # real GetOutboundStatus gRPC call
```

`fetch-upstream.sh` and `build.sh` refuse to continue when the tag, the archive
checksum or the Go toolchain differs from the pinned values.

## Test configurations

`configs/` holds templates with `{{PLACEHOLDER}}` tokens only. `render-configs.py`
fills them with freshly generated UUIDs, passwords, REALITY keys and paths, and
writes plain configs into the work directory. Every template binds to
`127.0.0.1`; no listener can reach the LAN.

| Config | Purpose |
|---|---|
| `vless-reality-xhttp` | VLESS + REALITY + XHTTP, config test and real transfer |
| `vless-reality-tcp-vision` | VLESS + REALITY + RAW/TCP + Vision, config test and real transfer |
| `vless-tls-xhttp` | VLESS + TLS + XHTTP, self-signed certificate actually validated |
| `vless-grpc-tls` | VLESS + gRPC + TLS |
| `vmess-ws-tls` | VMess + WebSocket + TLS |
| `trojan-tls` | Trojan + TLS |
| `hysteria2` | Xray-native Hysteria v2 over UDP/QUIC (`protocol: hysteria`, `version: 2`, transport `hysteria`) |
| `shadowsocks`, `socks`, `http`, `wireguard` | presence/config-compatibility checks only; not VPN Manager v1 support |
| `tproxy` | dokodemo-door + `sockopt.tproxy` syntax and module presence only; performs no network change |
| `observatory` | `api` inbound + observatory app on 127.0.0.1 for the gRPC call |

The Hysteria v2 scenarios use the native Xray configuration. `hysteria2://` /
`hy2://` import is out of scope: VPN Manager v1 keeps VLESS, VMess and Trojan.

## Scope

These scripts verify the Xray engine only. They do not build the `vpnmanager`
APK, do not touch `Makefile`/`go.mod`, do not install anything on the router and
do not change firewall, routing, DNS or any other system setting.
