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

## Directory ownership

The work directory may be shared with other work, so the scripts never delete a
directory they cannot prove they own. A directory created by this task carries a
marker file:

* `source/Xray-core/.task78-source` — `task=78`, the pinned tag and commit;
* `source-repro/`, `build-repro/`, `tests/observatory-client/` — `.task78-owner`
  containing `task78-owner-v1`;
* `configs/server/`, `configs/client/`, `secrets/` — `.task78-owner`; only
  generated `*.json`, the marker and the TLS key pair are ever replaced.

If such a path exists without its marker, the script stops with a message that
says what to move aside. It does not delete, and it does not reuse foreign data.
A previous extraction is replaced only when the marker matches the pinned
tag/commit; extraction happens in a private `mktemp` directory first and is moved
into place only after it succeeded.

## Order of operations (WSL2 Ubuntu 24.04)

```sh
tools/xray/fetch-upstream.sh          # tag -> commit, archive SHA-256, extraction
tools/xray/build.sh                   # both targets from the same tree
tools/xray/verify-static.sh           # asserted ELF class/order/machine, linkage, strip, metadata
tools/xray/render-configs.py --work-dir ~/work/task78-work \
    --xray ~/work/task78-work/build/wsl2-amd64/xray --templates tools/xray/configs
tools/xray/verify-configs.sh          # `xray run -test -c` for every config
tools/xray/host-tests.sh              # real loopback client <-> server transfers
tools/xray/observatory-check.sh       # real GetOutboundStatus gRPC call
tools/xray/router-tier2/selftest.sh   # stage-2 helper safety, no router involved
tools/xray/stage2b/stage2b.sh          # stage-2b scenario on the device; see stage2b/README.md
```

`fetch-upstream.sh` and `build.sh` refuse to continue when the tag, the archive
checksum or the Go toolchain differs from the pinned values.

### Asserted static properties

`verify-static.sh` is a check, not a report. It fails (exit 1) unless, for each
target declared in `upstream.lock.json`: the file is `ELF64`, little-endian, and
built for the expected machine (`AArch64`, `Advanced Micro Devices X86-64`); it has
no `INTERP` program header and no `.symtab` section; `go version -m` reports the
pinned toolchain and the `github.com/xtls/xray-core/main` package path; and `stat`
plus `sha256sum` succeed with a 64-character digest. The failure reason is written
to `logs/static-verification.txt`, and an unverifiable step never yields a PASS.

### Build and check exit statuses

`build.sh`, `repro-check.sh`, `verify-static.sh` and `observatory-check.sh` never
run a build or a measurement through a pipeline whose exit status belongs to the
pipe: POSIX `/bin/sh` reports the status of the last command only, so
`go build ... | tee` would report `tee`'s success and hide a failed build. They
write the output to the log file, read the status explicitly and fail on any
non-zero exit. This is covered by regression tests recorded in
`analysis/78-xray-build-integration.md` §10.

## Mandatory matrix

`matrix.json` is the single source of truth for what must exist and what must be
run. It declares, per scenario, which config roles are required (`roles`), the
server and SOCKS ports, the transport, and whether the scenario belongs to the
mandatory host-to-host set (`host_test`). It also lists the standalone configs
(`observatory.json`).

Consequences enforced by the scripts:

* `render-configs.py` fails when a declared template is missing, so a mandatory
  config cannot silently drop out of the matrix;
* `verify-configs.sh` requires every declared config to exist. A missing one is
  reported as `SKIP` **and** fails the run (`exit 1`); it is never counted as a
  pass. Rendered configs that the matrix does not declare are tested and counted
  separately as `extra`;
* `host-tests.sh` fails on a missing config of a mandatory host scenario instead
  of skipping it, reports `PASS / FAIL / SKIP` counts, requires `SKIP = 0`, and
  verifies both the process and the listener are gone after every scenario and at
  the end of the run.

## Test configurations

`configs/` holds templates with `{{PLACEHOLDER}}` tokens only. `render-configs.py`
fills them with freshly generated UUIDs, passwords, REALITY keys and paths, and
writes plain configs into the work directory. By default every template binds to
`127.0.0.1` and every client dials `127.0.0.1`; no listener can reach the LAN. The
three options described under *Non-loopback rendering* are the only way to change
that, and they exist for the Stage-2 router test.

| Config | Purpose |
|---|---|
| `vless-reality-xhttp` | VLESS + REALITY + XHTTP, config test and real transfer |
| `vless-reality-tcp-vision` | VLESS + REALITY + RAW/TCP + Vision, config test and real transfer |
| `vless-tls-xhttp` | VLESS + TLS + XHTTP, self-signed certificate actually validated |
| `vless-grpc-tls` | VLESS + gRPC + TLS |
| `vmess-ws-tls` | VMess + WebSocket + TLS |
| `trojan-tls` | Trojan + TLS |
| `hysteria2` | Xray-native Hysteria v2 over UDP/QUIC (`protocol: hysteria`, `version: 2`, transport `hysteria`) |
| `shadowsocks`, `socks`, `http`, `wireguard` | presence/config-compatibility checks only; not VPN Manager v1 support. WireGuard has a client config only, because upstream has no WireGuard server inbound |
| `tproxy.server.json` | dokodemo-door + `sockopt.tproxy` syntax and module presence only; performs no network change |
| `observatory.json` | `api` inbound + observatory app on 127.0.0.1 for the gRPC call |

### Non-loopback rendering (Stage 2 only)

`render-configs.py` accepts three options that exist only for the router test, where
the server runs in WSL2 and the client runs on the device:

```text
--bind ADDR           server-role inbound address (default 127.0.0.1)
--server-addr ADDR    address client-role outbounds dial (default 127.0.0.1)
--inline-client-certs embed the test certificate in client configs
```

With no option the output is identical to the loopback-only configurations
above, so Stage 1 is unaffected. `--bind` and `--server-addr` pass
`validate_address`, which refuses `0.0.0.0`, broadcast, multicast, reserved and
non-IPv4 values: a rendered config can never listen on every interface. The SOCKS
inbound of a client config stays `127.0.0.1`, and the observatory API stays on
loopback.

`--inline-client-certs` replaces `certificateFile` with the inline `certificate`, so
a client config copied to the router carries its pinned test certificate, needs no
second file and keeps the prepared test directory at the four names `cleanup.sh`
recognises. Certificate verification stays enabled; no template uses
`allowInsecure`.

The Hysteria v2 scenarios use the native Xray configuration. Since Task 134
(2026-12-14) `hysteria2://` / `hy2://` import is part of the product scope, but
these Task 78 fixtures remain engine-compatibility evidence, not target product
tests. VPN Manager v1 supports VLESS, VMess, Trojan and Hysteria2.

## Stage-2 helpers

`router-tier2/` contains the conditional helpers for a router test, which has
never been run against a device. `prepare.sh` validates the plan (including an
approval line that references the owner's decision as `commit <sha>` or
`message "<text>"`; `PENDING`, an empty value and placeholders are refused), the
AArch64 ELF header (read with `hexdump`, `od` as the fallback), loopback-only
listeners and free space/RAM before creating anything, then creates the test
directory with explicit, verified modes (directory and `xray` `0700`;
`client.json`, `plan.txt` and the marker `0600`). It refuses to run while a
leftover PID record `/tmp/task78dl-<token>.pid` exists. `cleanup.sh` stops a
process only when the kernel-resolved `/proc/<pid>/exe` is exactly `<dir>/xray`
and its start time is not older than the recorded creation time — `argv[0]` is not
trusted, so a client started as `./xray` cannot survive cleanup — then confirms
that the process and its listening sockets are gone before removing the four
names `prepare.sh` creates. A foreign file, an unreadable PID record or an
unidentifiable process stops the run and changes nothing. Their guarantees and
thresholds are documented in `router-tier2/README.md`, and
`router-tier2/selftest.sh` demonstrates them on the build host without touching a
router. `router-tier2/plan-template.txt` is the plan file `prepare.sh` requires;
its `BIND: 127.0.0.1` line describes the router-side client inbound only — the
Stage-2 server runs in WSL2 and is never copied to the device.

### WSL2 address and the inbound firewall (Stage 2 only)

The Stage-2 server listens on the WSL2 LAN address, which is assigned by DHCP on
the Windows side and can change. `preflight-wsl.sh` reads it from the live
interface (`SERVER_ADDR=<addr>`) and re-checks it before each scenario with
`--expect ADDR`, so a stale value is never passed to the device. That helper runs
in WSL2; the device has no `wsl.exe`.

Every WSL2-side process of a scenario runs as its own systemd transient unit,
`task78-<token>-<role>`, started with
`systemd-run --user --unit=… --property=KillMode=control-group --property=RuntimeMaxSec=…
--property=TimeoutStopSec=10` and stopped with `systemctl --user stop <unit>`. The unit
name is the identity: systemd puts every process of the unit into one cgroup, and
`KillMode=control-group` (the default, set explicitly) makes a stop or an expiry take
that whole cgroup — including a child the helper forked — so no PID, start time or
command-line hash has to be tracked, and no process is ever selected by name pattern.
A unit that has already gone makes `systemctl stop` exit 5; the documented cleanup
tolerates that and then checks the state — active state, `ControlGroup` and the
listening sockets — instead of trusting an exit code, and it lists any remaining
`task78-*` unit so a mistyped token cannot look like a clean run. The units live in the
user manager: a unit started in one `wsl.exe` session was still active with the same
main PID, and still stoppable, in the next (`analysis/78-xray-build-integration.md`
§15.3). `wsl-units-selftest.sh` runs the whole sequence on the build host with the real
AMD64 binary, without a router. `wsl-cleanup-selftest.sh` runs the Phase 6 cleanup block itself, extracted
from the report, against prepared units, failing `ss`/`systemctl` stand-ins and
both this scenario's and another scenario's Xray process. On the device the equivalent bound is `setsid timeout
-s TERM 180`, and the recorded PID is the client's own, because `cleanup.sh` confirms
identity by the resolved executable path.

Reachability from the device needs the Hyper-V firewall of the WSL VM to accept
inbound connections. Stage 2A relies on the owner's global
`DefaultInboundAction=Allow` for the WSL Creator ID: no per-port Hyper-V rule is
created, and Windows Firewall is not disabled. The measured state and the probes
that confirmed the path are recorded in `analysis/78-xray-build-integration.md`
§12.

## Scope

These scripts verify the Xray engine only. They do not build the `vpnmanager`
APK, do not touch `Makefile`/`go.mod`, do not install anything on the router and
do not change firewall, routing, DNS or any other system setting.
