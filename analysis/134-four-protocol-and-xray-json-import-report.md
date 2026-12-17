# Task 134 — Four-protocol support and safe Xray JSON import

**Date:** 2026-12-14
**Branch:** `work` (not merged)
**Starting HEAD:** `df96cd6d66d1d98f590d9233b9b359e953f69111` — Task 133: record 10-hour tunnel stability report
**Final decision:** **PASS for host and build scope.** Target Hysteria2 traffic verification is **BLOCKED/PENDING** in this task because the owner did not authorize the exact AX3000T operation and test window at that time; this was later superseded by Task 150 target verification (§13, `analysis/150`).

This report records what actually works and what remains unverified. It does not
claim target verification, owner acceptance or independent external audit.

---

## 1. Owner decisions and normative documents

- `analysis/14-stage2-decisions.md` — D-04 extended on 2026-12-14 with
  Hysteria2 (`hysteria2://`, `hy2://`, Xray `protocol: hysteria` version 2 over
  the Hysteria transport with TLS) and with Xray JSON import as parse →
  typed-model conversion only. The historical three-protocol wording and the
  later D-15 sentence are preserved and marked as superseded in part.
- `analysis/16-user-decisions-1-82.md` — new owner decision row 83, dated
  2026-12-14.
- `AGENTS.md` — protocol restriction updated to the four approved protocols,
  with D-04 as the normative owner.
- `ROADMAP.md` — Phase 3 extension records four protocols, safe JSON conversion
  and the evidence levels; the accepted Task 104 merge state is unchanged.
- `analysis/22-scope-v1.md` — Hysteria2 and URI/JSON import added to v1 scope;
  arbitrary Xray JSON execution excluded; version-pinned capability matrix
  added in §1.1.
- `analysis/17-requirements-matrix.md` — REQ-173…REQ-180 added; active count 92.
- `analysis/12-stage2-ubus-api.md` — `preview`, `confirm`, `cancel_preview`,
  SID binding, 5-minute expiry, 32-preview staging limit, one-shot consumption
  and the rule that manual JSON uses preview rather than `add`.
- `analysis/13-stage2-data-models.md` — new typed fields, no schema-version
  increment because all fields are additive optional fields; legacy records load
  with zero defaults; expanded override comparison.
- `analysis/11-stage2-component-contracts.md` — Subscription Manager and Xray
  Compiler contracts updated.
- `analysis/23-test-plan.md` — Task 134 host evidence and the separate target
  status.
- `analysis/52-runtime-integration-plan.md` — runtime ownership note.
- `analysis/78-xray-build-integration.md`, `analysis/80-e05-target-integration-test-plan.md`,
  `analysis/104-phase3-delivery-report.md`, `analysis/105-phase4-delivery-report.md`,
  `tools/xray/README.md` — historical scope statements annotated.
- `analysis/00-README.md` — Task 134 status and report reference.

Stale three-protocol statements were searched for. Remaining ones are historical
Task 104/105 statements and are annotated as such.

---

## 2. Pinned engine and capability matrix

- Xray: `v26.11.9`
- Commit: `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`
- Build: full upstream `main/distro/all`, no fork, no local patch, no Minimal
  registry.
- Validator: WSL2 amd64 binary, reported as
  `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/amd64)`.

The full matrix is in `analysis/22` §1.1. Summary:

| Capability | URI | Xray JSON | Typed model | Compiler | Pinned `run -test` | Runtime |
|---|---|---|---|---|---|---|
| VLESS | yes | yes | yes | yes | yes | existing loopback evidence |
| VMess | yes | yes | yes | yes | yes | existing loopback evidence |
| Trojan | yes | yes | yes | yes | yes | existing loopback evidence |
| Hysteria2 | yes | yes | yes | yes | yes | **target not verified** |
| TCP/RAW, WS, gRPC, XHTTP, HTTPUpgrade, mKCP, Hysteria transport | yes | yes | yes | yes | yes | host only for new fields |

The Hysteria2 outbound protocol and the Hysteria transport are not conflated:
Hysteria2 uses `protocol: "hysteria"` **and**
`streamSettings.network: "hysteria"` with TLS.

---

## 3. URI formats

`internal/subscriptions/parse.go` supports:

- `vless://`
- `vmess://` standard, URL-safe and unpadded Base64 JSON share links
- `trojan://`
- `hysteria2://`
- `hy2://`

Preserved fields include:

- VLESS: UUID, exact `spx` value, `encryption` including validated ML-KEM form,
  `xtls-rprx-vision` and `xtls-rprx-vision-udp443`, REALITY public key, short ID,
  fingerprint, ALPN, WS path/Host, gRPC service name/authority/multi-mode,
  XHTTP path/host/mode, HTTPUpgrade, mKCP values, TLS ECH and certificate pin.
- VMess: UUID, `alterId`, cipher/security, transport, TLS/REALITY fields,
  gRPC/XHTTP/HTTPUpgrade/mKCP fields.
- Trojan: password, TLS, WS, gRPC, XHTTP, HTTPUpgrade, mKCP and the relevant
  transport fields.
- Hysteria2: authentication, default port 443, SNI, ALPN `h3`, ECH and
  `pinSHA256`.

Rejected explicitly:

- Hysteria `obfs`/Salamander and `obfs=gecko`; the pinned Hysteria transport
  has no obfuscation parameter.
- Hysteria multi-port authorities and port hopping.
- `insecure=1`.
- `hysteria2+realm`.
- Unknown or duplicate query parameters.
- Transport-specific parameters used with the wrong transport, including
  `servicename`/`authority`/`multimode` outside gRPC, `mode` outside XHTTP,
  `spx` outside REALITY, and `alpn`/`fp` without TLS.
- Malformed ML-KEM encryption, UUIDs, keys, pins, ECH configs and ports.

`support-x25519mlkem768=true` is treated as a capability hint and is not emitted
into the generated Xray configuration.

ECH is decoded and checked as a sequence of ECHConfig values: version `0xfe0d`,
non-zero length, exact bounds. Invalid Base64 or invalid structure is rejected
before Xray starts.

---

## 4. Xray JSON import

`internal/subscriptions/json_import.go` accepts:

1. A single Xray outbound object.
2. An array of Xray outbound objects.
3. A full Xray configuration with an `outbounds` array.
4. JSON delivered through the existing URL/file subscription source. Manual JSON
   uses `preview` → `confirm`; direct `add` with `json` is rejected.

Behavior:

- Only VLESS, VMess, Trojan and Hysteria2 outbounds are converted.
- `vnext` endpoints and every user are expanded; every Trojan `servers` entry is
  expanded; Hysteria uses its single supported server structure.
- Full-configuration system sections are not imported. Each ignored section is
  named in the preview warning and `ignored_sections`.
- `freedom`, `blackhole`, `dns` and `loopback` outbounds are skipped and shown in
  preview warnings. Unknown proxy protocols are rejected entries.
- `proxySettings`, `sendThrough`, `targetStrategy`, mux, sockopt, `tcpSettings`,
  unknown outbound fields, unknown `streamSettings` fields and unsupported
  connection-affecting TLS fields reject that outbound. They are not silently
  discarded.
- Transport blocks must match the selected network: `tlsSettings` requires TLS,
  `realitySettings` requires REALITY, and WS/gRPC/XHTTP/HTTPUpgrade/KCP/Hysteria
  blocks require the matching network.
- Input is bounded to the existing 1 MiB import limit, maximum depth 32, maximum
  outbound count and maximum expanded server count. Duplicate object keys,
  malformed UTF-8, trailing JSON, invalid types, invalid ports and credentials
  are rejected. A failed parse causes no persistence.
- Parser errors never include UUIDs, passwords or authentication values.

Multi-endpoint and multi-user names are deterministic: the tag or `host:port`
plus `#n`, with source order preserved.

---

## 5. Typed model and persistence

`subscriptions.Server` and `ServerView` gained typed fields for:

- VLESS encryption and flow.
- REALITY SpiderX.
- gRPC authority and multi-mode.
- XHTTP mode.
- HTTPUpgrade path/host.
- mKCP values.
- Hysteria authentication.
- ECH configuration list.
- Pinned peer certificate SHA-256.

`storedServer`, `toStored`, `fromStored` and the API/server views carry the same
fields. The schema version remains 1 because every field is additive and
optional. Legacy records load with zero defaults; no value is fabricated.
`servers.json` remains mode 0600 through `internal/storage`; the original JSON is
never stored and no raw JSON backup field exists.

The manual override comparison now includes every non-secret connection field,
including VLESS flow and encryption, REALITY short ID/SpiderX, gRPC and XHTTP
fields, mKCP values, ALPN, ECH and pin. Credentials remain excluded, as before.

---

## 6. API, ACL and LuCI

API methods added to the existing `vpnmanager.subscriptions` object:

- `preview` — non-mutating parse, returns non-secret summary and a `prv_` ID.
- `confirm` — consumes the preview once and persists exactly that set.
- `cancel_preview` — discards the staged set.

The preview is bound to the authorized rpcd SID, expires after 5 minutes, is
limited to 32 staged previews, is consumed once, is lost on daemon restart and
is never written to persistent storage. A different SID receives
`VM_ERR_FORBIDDEN`. Partial import requires `allow_partial=true`; a rejected
partial confirmation consumes the preview, so the user must preview again.

Registry and ACL both include the new methods. The ACL count is 13 objects,
51 methods: 21 read, 27 control, 3 admin.

LuCI `subscriptions.js` adds:

- A JSON textarea and a JSON file picker with a 1 MiB client check.
- Preview table with name, protocol, address, transport/security.
- Protocol counts, ignored sections, warnings and per-entry rejection reasons.
- Explicit partial-import checkbox.
- Confirm and cancel buttons.
- Error displays for failed RPC, expiry and rejected confirmation.

The page does not show UUIDs, passwords, Hysteria auth, REALITY sensitive key
material, source URLs or raw credentials. It does not expose a raw Xray editor.
Pressing “Добавить” with pasted/selected JSON runs preview instead of a direct
commit.

---

## 7. Compiler and invariants

`internal/xray/compiler.go` generates all four protocols from `ServerSpec` only:

- VLESS with validated encryption, flow, TLS/REALITY, WS/gRPC/XHTTP/
  HTTPUpgrade/KCP.
- VMess with `alterId: 0` and validated security.
- Trojan with TLS.
- Hysteria2 with `protocol: "hysteria"`, `settings.version: 2`, address, port,
  `streamSettings.network: "hysteria"`, `security: "tls"`, `tlsSettings` and
  `hysteriaSettings.version: 2` with `auth`.

The compiler rejects:

- Unknown protocols and transports.
- Hysteria2 without the Hysteria transport, TLS, auth or address/port.
- REALITY with anything except VLESS on TCP/XHTTP.
- ALPN with REALITY.
- TLS extensions with `security: none`.
- Invalid ECH structure and invalid 32-byte pin hex.
- gRPC without a service name.
- VLESS flow outside TCP with TLS/REALITY.
- Unsafe or malformed IDs and server tags.

Static invariants verify the expected system sections, no inbound, unique
server tags, balancer consistency, the Hysteria2 dual-level structure and that
no imported system section survives.

---

## 8. Commands and results

### 8.1 Go tests and static checks (Linux/WSL2, Go 1.27.4)

```text
go test ./...
```

Result: all packages pass, including `cmd/vpnmand` and
`internal/subscriptions`, `internal/xray`, `internal/api`, `internal/ubus`.
`cmd/vpmtestctl` has no test files.

```text
go test -race ./internal/profiles ./internal/xray ./internal/api \
  ./internal/subscriptions ./internal/engine ./internal/ubus
```

Result: pass.

```text
go test -race ./internal/subscriptions ./internal/api
```

Result: pass after the final change.

```text
go vet ./...
gofmt -l internal cmd tools/xray/testdata/compiler-gen
git diff --check
```

Result: `go vet` pass; `gofmt` output empty; `git diff --check` clean.

Windows host `go test ./...` still fails only the known
`cmd/vpnmand` tests that require kernel `flock`; Linux/WSL2 passes. This is a
platform limitation, not a Task 134 regression.

### 8.2 Pinned Xray validation

Nine generated configurations were validated with the pinned binary:

```text
xray run -test -c <file>
```

Fixtures:

- `vless-reality-tcp-vision.json`
- `vless-reality-tcp-vision-udp443.json`
- `vmess-ws-tls.json`
- `trojan-tls.json`
- `hysteria2-tls.json`
- `vless-grpc-tls.json`
- `vless-httpupgrade-tls.json`
- `vless-kcp-tls.json`
- `vless-xhttp-tls.json`

Result: **9/9 `Configuration OK.`** The pinned binary prints its normal
deprecation warnings for Trojan, gRPC, HTTPUpgrade, WebSocket and VMess; these
are warnings, not configuration errors.

### 8.3 LuCI checks

```text
node tools/luci/check-artifacts.js
node tools/luci/check-profile-state.js
node tools/luci/check-profiles-assign.js
node tools/luci/check-rpc-contract.js
node tools/luci/check-rpc-errors.js
node tools/luci/check-ui-hygiene.js
node tools/luci/test-artifacts.js
```

Result: all PASS. `check-rpc-contract` now covers subscriptions
list/add/preview/confirm/cancel/autoupdate.

### 8.4 ARM64 static build

```text
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -trimpath -buildvcs=false -ldflags "-s -w" \
  -o /tmp/vpnmand-task134-arm64 ./cmd/vpnmand
```

Result: pass.

- Size: 12 452 000 bytes.
- SHA-256: `454a05661f05ad7288e14471d9e2b494374e7104986002a4b5ca5e978096fc97`.
- `file`: ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped.

### 8.5 Target

**BLOCKED/PENDING.** No AX3000T installation, process launch, service restart,
network change or target traffic test was performed. Owner authorization for the
exact operation and test window is required.

---

## 9. Changed files

Modified:

- `AGENTS.md`, `README.md`, `ROADMAP.md`
- `analysis/00-README.md`, `analysis/11-stage2-component-contracts.md`,
  `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`,
  `analysis/14-stage2-decisions.md`, `analysis/16-user-decisions-1-82.md`,
  `analysis/17-requirements-matrix.md`, `analysis/22-scope-v1.md`,
  `analysis/23-test-plan.md`, `analysis/52-runtime-integration-plan.md`,
  `analysis/78-xray-build-integration.md`,
  `analysis/80-e05-target-integration-test-plan.md`,
  `analysis/104-phase3-delivery-report.md`,
  `analysis/105-phase4-delivery-report.md`
- `internal/api/features.go`, `internal/api/features_test.go`
- `internal/engine/engine.go`
- `internal/subscriptions/features.go`, `internal/subscriptions/manager.go`,
  `internal/subscriptions/model.go`, `internal/subscriptions/parse.go`,
  `internal/subscriptions/parse_test.go`, `internal/subscriptions/store.go`
- `internal/ubus/registry.go`, `internal/ubus/registry_test.go`,
  `internal/ubus/sessionauth_test.go`
- `internal/xray/compiler.go`, `internal/xray/config.go`,
  `internal/xray/invariants.go`
- `luci/acl.d/luci-app-vpnmanager.json`
- `luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js`
- `tools/luci/check-rpc-contract.js`
- `tools/xray/README.md`, `tools/xray/testdata/compiler-gen/main.go`

New:

- `internal/subscriptions/json_import.go`
- `internal/subscriptions/json_import_test.go`
- `internal/subscriptions/preview.go`
- `internal/subscriptions/preview_test.go`
- `internal/subscriptions/persistence_test.go`
- `internal/xray/four_protocol_test.go`
- `analysis/134-four-protocol-and-xray-json-import-report.md`

Not part of the task and not staged: `.wsl_tmp_config` and the protected
`task77-documentation-corrections.patch`.

---

## 10. Audit findings and fixes

This was a fresh review pass over the complete diff, not an external independent
audit. It found and fixed these issues in the same branch:

| Severity | Finding | Fix |
|---|---|---|
| Critical | `subscriptions.add` accepted manual `json` and committed without preview, bypassing the required workflow | `add` rejects manual JSON; LuCI routes JSON input to `preview`; test added |
| Major | JSON `tlsSettings`, `wsSettings`, gRPC/XHTTP/HTTPUpgrade/KCP/Hysteria blocks could be silently ignored when they did not match the selected network/security | Mismatched blocks are rejected with a clear reason; tests added |
| Major | URI `spx`, `mode`, gRPC parameters and ALPN could be accepted and then silently dropped by the compiler | Wrong-transport and REALITY/ALPN combinations are rejected; tests added |
| Major | ECH was checked only as Base64, so a malformed ECH config could reach Xray | ECHConfig structure and bounds are validated in parser and compiler |
| Major | Compiler accepted invalid ECH/pin from legacy records | Compiler validates both before building the configuration |
| Major | One outbound with very many users could allocate beyond the server limit | Per-outbound expansion limit added |
| Major | Invalid UTF-8 was replaced by the JSON decoder | Input must be valid UTF-8 |
| Major | Manual override comparison did not include VLESS `flow` | `flow` added to the canonical comparison |
| Minor | Docs still said eight generated fixtures and, in places, three protocols or “D-04 unchanged” | Corrected to nine fixtures and annotated historical wording |
| Minor | LuCI preview test read the pre-mutation text snapshot | Test reads the current tree |
| Minor | Unused `currentPreview` state and a redundant pin check | Removed/cleaned |

No Critical or Major finding remains known.

---

## 11. Remaining limitations and accepted risks

1. **Target Hysteria2 verification is not done.** No real QUIC tunnel, process
   ownership check, HTTPS payload checksum or egress comparison was performed.
   This is the main remaining evidence gap and is BLOCKED/PENDING owner
   authorization.
2. **No independent external audit.** This report records a separate review pass
   by the implementation agent. It is not proof by an independent party.
3. **LuCI UI was not viewed in a real browser.** The view passes the sandbox,
   artifact and RPC contract checks, but visual layout, the native file picker
   and real `uhttpd` behavior were not observed.
4. **No real provider subscription test.** URI and JSON fixtures are synthetic.
5. **ECH structural validation is conservative.** The code checks ECHConfig
   framing and version, not every extension inside an ECH config.
6. **Hysteria obfs and port hopping are unsupported by design.** The pinned
   transport has no matching parameter; these values are rejected, not mapped.
7. **Windows-only flock tests fail on the Windows host.** Linux/WSL2 is the
   source of Go test evidence for this task.

---

## 12. Final decision

**PASS** for the implemented, host-verified and build-verified scope:

- Four protocols are implemented through URI and typed Xray JSON conversion.
- Manual JSON cannot commit without preview and one-shot confirmation.
- Secrets are absent from preview responses and import reports.
- Existing records remain compatible without a schema-version bump.
- The compiler generates all four protocols; nine generated configurations are
  accepted by pinned Xray `v26.11.9`.
- All Go tests, race checks, static checks, LuCI checks and the ARM64 build pass.

**BLOCKED/PENDING** for the AX3000T Hysteria2 runtime test and for owner
acceptance. Do not mark the feature target-verified or merge it before the owner
authorizes the exact operation and test window and accepts the diff.

## 13. Task 150 follow-up — target Hysteria2/QUIC verification (17.12.2026)

The earlier target Hysteria2 BLOCKED/PENDING state is superseded for the
Hysteria2 transport check. Task 150 verified real Hysteria2/QUIC HTTPS traffic
on AX3000T through imported `srv_9d03e7828e6d`: generated config had only the
`protocol: hysteria` v2 / `network: hysteria` TLS+auth outbound, passed pinned
Xray `run -test`, ran under `vpmtestctl serve`, showed actual UDP conntrack
packets to `45.136.116.241:443`, distinct VPN egress `45.136.116.241` (`LT`)
versus DIRECT `178.66.70.101` (`RU`), matching access-log outbound tag and
matching static payload SHA-256, with failure/recovery and byte-for-byte
baseline restoration. No code changes; Phase 4 remains not accepted and `main`
unchanged. See `analysis/150` and `analysis/151`.
