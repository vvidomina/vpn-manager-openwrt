# VPN Manager for OpenWrt

VPN Manager is a VPN client manager for OpenWrt with a mobile-VPN-like user
experience: add a subscription, start the VPN with one action, and let the
product handle routing, the Xray engine and diagnostics without exposing
OpenWrt internals.

## Approved architecture

The approved design is a single OpenWrt package built around a Go daemon
(`vpnmand`), the full upstream Xray binary built by the project, a procd service
and a LuCI interface. Traffic policy, storage, logging and lifecycle rules are
defined by the project's normative documentation. Server selection uses the
standard Xray balancer and observatory. DNS is currently standard OpenWrt DNS in
the implemented product; DNS Manager is an approved v1 component scheduled for
Phase 7 (after Phase 6 Routing & Policy Manager) and is not yet implemented.
The project does not introduce a competing DNS subsystem before that phase.

## Planned product package

The planned product package will contain, in one `vpnmanager` APK:

- `vpnmand`, the Go daemon;
- the project-built upstream Xray binary;
- the procd init script;
- the LuCI interface and the rpcd ACL;
- the default configuration and log-rotation files.

The package is planned to conflict with the external `xray-core` package and to
retain its persistent data across `sysupgrade`. This describes the target
delivery, not a built artifact.

## Implementation status

### Implemented and verified within its stated scope

- The Go skeleton: project structure, configuration, lifecycle, logging and
  unit tests.
- The pure-Go ubus transport and the mandatory rpcd `session.access`
  authorization with SID-only identity.
- W-11 identity and ACL validation on a Xiaomi AX3000T.
- The R3 persistent storage layer and the procd init script, on host and Linux
  WSL2.
- The `vpnmand` host and cross build contract.
- Xray process integration: the single launcher and the Xray Manager exist, and
  `vpnmand` starts and stops the engine from the approved persistent
  configuration. The product path `procd → vpnmand → Component.Start() →
  ProcessManager.Start() → Xray` is `Target-verified` for the executed E-05
  scenarios (Task 103, `analysis/103`).
- Subscription import and the server registry: VLESS, VMess, Trojan and
  Hysteria2 parsing, URL, local-file and Xray JSON input, non-mutating preview
  and confirmation, normalization, accepted/rejected import reports,
  per-file atomic persistence for `servers.json` and `subscriptions.json`, with
  compensating handling and explicit storage errors for mixed or uncertain
  outcomes, the subscription and server ubus handlers, and the LuCI
  import/list/detail/update/remove flow.
  Host tests and AX3000T target API tests pass; the four LuCI views and the
  pasted-JSON import/update/remove flow are browser-tested (Task 138).

### Phase 4 — accepted by the owner and merged (2026-12-20, Task 169)

- The profile model, persistence and assignments, server/profile assignment
  reconciliation, profile API and LuCI pages, including the server/profile
  assignment workflow and truthful saved/applied/pending states.
- Deterministic Xray configuration generation for VLESS, VMess, Trojan and
  Hysteria2 (including HTTPUpgrade, mKCP, XHTTP and gRPC fields), static routing
  invariants, exact `xray run -test` validation and atomic
  last-known-good publication. The generated configuration has no inbound:
  system-wide traffic capture remains Phase 6.
- The loopback-only gRPC client of the native Xray observatory and its honest
  state reporting.

Host evidence: all Go tests pass under Linux/WSL (the Windows-only
`cmd/vpnmand` flock cases are platform-limited), the ARM64 static build
succeeds, nine Task 134 generated configurations (including Hysteria2) are
accepted by the pinned Xray binary, 3/3 original loopback transfers match
SHA-256, and the Observatory answers from a real process
(`analysis/105`). The corrective task also verifies the complete
`Engine.Enable` path with real storage, a real child process and a real
loopback transfer, and confirms that the balancer contains only servers of the
active profile (`analysis/106`). Phase 4 is accepted by the owner and merged into
`main`; target evidence is recorded in `analysis/141` and `analysis/171`.
C-01, C-02, C-07, C-08, C-09 (with limitations) and C-10 are PASS within their
recorded scopes; C-11 remains a historical target FAIL (not a VPN Manager
implementation defect; not relabelled PASS); T-08 and T-14 remain PARTIAL.
Acceptance is with the accepted external `apk-tools 3.0.5` limitation
(`analysis/14` §1.7, `analysis/173`). Residual risk: a failed `pre-deinstall`
hook may not prevent package removal and a live process may remain. Before
release, verify the exact target package-manager version and upstream fix
status and repeat the relevant lifecycle test; acceptance does not claim the
defect is fixed.

### Planned, not implemented or not verified

- System-wide traffic capture and network policy: nftables/fw4 rules,
  `ip rule`/`ip route`, fwmark, UDP allowlist.
- Release lifecycle scripts and the install manifest.
- OpenWrt SDK/APK packaging, the `xray-core` package conflict and `sysupgrade`
  retention.
- The remaining verification gates: trial operation and Release Candidate. The
  procd Integration Test (E-05) ran on the target in Task 103, Task 103-Final and
  Task 103-Final-2, including the seven protocol and transport scenarios and the
  L-01/L-09/L-12 lifecycle rows. The owner accepted E-05, so the Phase 2 exit
  gate is met; reboot and autostart were not exercised and remain a separate
  release blocker.

Phase 4 is accepted and merged, but the product is not release-verified.
System-wide traffic capture and network policy, the Phase 6 Transaction Manager,
later phases and the Release Candidate gate remain incomplete. Reboot, autostart
and full sysupgrade/restore remain separate release obligations. Phase 5 and
later phases are not accepted. See the internal overview and `analysis/141` for
the exact status and open limitations.

## Documentation

Start with [`analysis/00-README.md`](analysis/00-README.md) — the authoritative
internal project overview, status and document ownership map.

- [`AGENTS.md`](AGENTS.md) — mandatory operating rules for contributors and agents.
- [`analysis/14-stage2-decisions.md`](analysis/14-stage2-decisions.md) — decision register.
- [`analysis/17-requirements-matrix.md`](analysis/17-requirements-matrix.md) — requirements.
- [`analysis/10-stage2-architecture.md`](analysis/10-stage2-architecture.md) — architecture.
- [`analysis/52-runtime-integration-plan.md`](analysis/52-runtime-integration-plan.md) — runtime integration and paths.

Repository-authored documentation is written in English. Reports describe the
state at the time of execution; they are not a statement of current status.
