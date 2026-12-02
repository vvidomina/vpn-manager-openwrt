# VPN Manager for OpenWrt

VPN Manager is a VPN client manager for OpenWrt with a mobile-VPN-like user
experience: add a subscription, start the VPN with one action, and let the
product handle routing, the Xray engine and diagnostics without exposing
OpenWrt internals.

The product ships as a single `vpnmanager` package containing a Go daemon
(`vpnmand`), a project-built upstream Xray binary, a procd service and a LuCI
interface. Server selection uses standard Xray balancers and observatory;
traffic policy, storage, logging and lifecycle rules are defined by the
project's normative documentation.

## Status

Implementation is in progress. The Go skeleton, the pure-Go ubus transport,
the mandatory rpcd `session.access` authorization, the W-11 identity/ACL
validation on a Xiaomi AX3000T, the persistent storage layer (R3) and the
`vpnmand` build contract are complete and verified within their stated scopes.
Xray integration, network policy, gRPC observability, the release lifecycle
scripts, SDK/APK packaging and target-router runs are not implemented or not
verified. See the internal overview for the exact status and open blockers.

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
