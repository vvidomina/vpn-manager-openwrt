# VPN Manager for OpenWrt — Internal Project Overview

Authoritative internal navigation, current status and document ownership map.
Detailed specifications are not duplicated here; follow the links.

| Parameter | Value |
|---|---|
| Date of this revision | 2026-12-02 (Task 77, documentation governance) |
| Permanent branch | `main` |
| Baseline `main` | `30bf1334e3fe8099709c8abd9caa8e6fcaf9b613` (Task 76 integration) |
| Working branch | `task-77-documentation-governance` |
| Product stage | Runtime integration; R1–R3 complete within their scopes |
| Language | Repository-authored content is English; agent replies to the owner are Russian |

The baseline SHA is the `main` commit from which this documentation revision was
prepared. Status statements below describe the repository at that baseline, not
the moment any individual report was written.

## 1. Current status

### Completed and verified

- **Architecture and contracts.** U9 architecture, component contracts, ubus API
  registry, data models, traffic model, state machines, scope and decision
  register are approved and documented (Documents 10–22).
- **Go skeleton (Stage 1 implementation).** Project structure, configuration,
  lifecycle, logging, error handling and unit tests (Reports 48–50).
- **E2 — ubus transport.** Pure Go, no cgo; 13 objects and 48 methods
  (Report 67).
- **E3 — authorization.** Mandatory rpcd `session.access`, fail-closed, 2 s
  deadline, SID-only identity; audit actor via `session.get` (Report 68).
- **W-11 — identity and ACL on target.** 12/12 criteria in one sequential run on
  Xiaomi AX3000T (OpenWrt 25.12.6), 50 PASS / 0 FAIL / 0 ABORT; 13 objects on
  the real `ubusd` (Report 69).
- **R3 — persistent storage and procd script.** `/etc/vpnmanager` with defaults
  and one-time legacy migration, CLI and runtime paths, init script without
  UCI; H-08/H-09 PASS on host and Linux WSL2 (Report 75).
- **Build contract.** `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, stripping
  for `vpnmand`, standard Go Build ID, CRLF-safe `fmt-check`, `go 1.27.4`
  minimum toolchain (Report 76).

### Not implemented or not verified

- **E-05 — procd lifecycle.** BLOCKED: no procd/OpenWrt in the available
  environment. `term_timeout 20` is configured but not proven under procd.
- **Xray runtime.** Launcher, Xray Manager, generated configuration, gRPC
  `ObservatoryService`, ARM64 runtime, end-to-end connection: not implemented
  or not run.
- **Network policy.** nftables/fw4 rules, `ip rule`/`ip route`/fwmark, UDP
  allowlist, router-traffic exclusion: not implemented.
- **Release lifecycle.** `tools/test-install.sh`, `tools/test-remove.sh` and the
  shared install manifest do not exist.
- **Packaging.** OpenWrt SDK 25.12.6 build, APK metadata, conflict with external
  `xray-core`, `sysupgrade` retention: not tested.
- **Target operation.** Test Build, procd Integration Test, trial operation,
  Release Candidate: none performed.

### Known limitations

- L-1: audit actor exists, audit persistence does not.
- L-2: ACL groups verified through `session.grant`, not a full login with the
  application ACL file.
- L-3: invalid `session.access` responses tested by mock fault injection, not by
  modifying real rpcd.
- L-4: `TestValidConfigStarts` is unstable; the instability predates Task 69.
- L-5: the installed `uhttpd` differs from the Task 66 pin.

W-11 verifies identity and ACL only. It does not verify method business logic,
procd, Xray, gRPC or routing.

## 2. Next planned work

1. Complete Task 77 (documentation governance) and obtain owner review.
2. Task 78 — migrate remaining historical documents to English.
3. R4 — Xray launcher and Xray Manager, single-instance locking, generated
   configuration and validation.
4. Observatory/gRPC client and honest observability states.
5. Network policy implementation and its target test windows.
6. `test-install.sh`, `test-remove.sh`, install manifest, Test Build and procd
   Integration Test.
7. SDK/APK packaging, conflict validation, `sysupgrade` retention, trial
   operation, Release Candidate.

## 3. Document ownership map

One canonical owner per technical subject. Other documents reference it rather
than restating its values.

| Subject | Owner | Notes |
|---|---|---|
| Project navigation, status, ownership | `00-README.md` | This file |
| Agent operating rules, language, Git, safety | `../AGENTS.md` | Rules only |
| Architecture, staged apply, resource ownership | `10-stage2-architecture.md` | State axes summarized here, detailed in 20 |
| Component contracts and responsibilities | `11-stage2-component-contracts.md` | |
| ubus API, methods, ACL registry | `12-stage2-ubus-api.md` | Single API registry |
| Data models, schemas, file paths, limits | `13-stage2-data-models.md` | Runtime paths also in 52 §9 |
| Decision register and decision status | `14-stage2-decisions.md` | Includes D-04, D-15, Q-1…Q-10, O-1…O-5 |
| User decision rows 1–82 | `16-user-decisions-1-82.md` | Register with superseded markers |
| Requirements and acceptance traceability | `17-requirements-matrix.md` | Single REQ registry |
| Traffic routing model, Xray selection, DNS/UDP | `18-priority-model.md` | |
| VPN, subscription, device and maintenance states | `20-state-machines.md` | |
| Conflicts, risks and open questions | `21-conflicts-risks-open-questions.md` | |
| v1 scope: must/lite/meas/defer/out | `22-scope-v1.md` | |
| Test plan, windows, scenarios, gates | `23-test-plan.md` | |
| Runtime integration, paths, procd, packaging | `52-runtime-integration-plan.md` | Paths: §9 |
| Lifecycle scripts and APK lifecycle contract | `71-lifecycle-scripts-spec.md` | |
| Build flags and toolchain contract | `76-project-build-flags-audit.md` | Host and cross contracts separately |
| Historical evidence (Xray build study) | `73-xray-build-comparison.md` | Not current build authority |
| Historical evidence (R3 implementation) | `75-storage-procd-implementation-report.md` | E-05 remains BLOCKED |

### Document classes

| Class | Documents |
|---|---|
| Current normative specification | 10, 11, 12, 13, 14, 16, 17, 18, 20, 21, 22, 23, 52, 71, 76 |
| Decision register | 14 (normative), 16 (user rows), 07 (decision-impact register, partly superseded) |
| Navigation and instructions | `../README.md`, this file, `../AGENTS.md` |
| Implementation or verification report | 24–41, 44–51, 53–56, 60–70, 71-report, 73, 75, 76 |
| Historical or superseded | 01–09, 15, 19, 24–51 where superseded, 73 (build decision superseded by D-15) |

## 4. Key constraints

- **D-15:** only the full, unmodified upstream `XTLS/Xray-core` build with the
  standard registry. No fork, local patch or Minimal variant.
- **D-04:** VLESS+REALITY, VMess and Trojan remain in v1; the full build is not
  grounds to narrow or widen that set.
- **Xray version:** `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`.
- **Lifecycle chain:** `procd → vpnmand → Xray Manager → launcher → xray`.
- **Single instance:** one managed Xray process; orphaned Xray is refused.
- **Storage:** `/etc/vpnmanager/settings.json`; no `/etc/config/vpnmanager`.
- **Logs:** three files, fixed 1 MB rotation threshold, `logrotate` +
  `copytruncate`.
- **Excluded:** Blocklists/AdBlock, P4/P0 subsystems, DNS Manager, custom
  health/failover, analytics, resource monitoring, VPN IPv6 in v1.

## 5. Documentation rules

- Repository-authored content is English (see `AGENTS.md` §2).
- Reports keep their execution-time state and must not be read as current
  status.
- Superseded decisions stay in the registers with an explicit marker.
- Requirement and scenario IDs are never reused or deleted.
- A change to a requirement updates its full traceability chain.

## 6. Documentation migration status

Task 77 establishes the governance model, English policy and navigation. The
canonical documents listed in §3 are being migrated to English document by
document; a document remains authoritative until its English revision replaces
it. Task 78 covers historical documents only after Task 77 is accepted.
