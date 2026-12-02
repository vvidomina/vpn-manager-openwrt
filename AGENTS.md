# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

This file contains operating rules only. It does not replace the normative
specifications; it tells agents where those specifications live and how to work.

## 1. Product purpose and core principles

VPN Manager is a simple, mobile-VPN-like manager for OpenWrt. The user adds a
subscription, performs one clear action to start the VPN, and the program
configures the required components, routing and DNS automation as far as the
approved architecture allows. Technical complexity must stay inside the product.

- Do not promise that every service works with every subscription or network.
- Use standard OpenWrt and Xray mechanisms before proposing new ones.
- Do not add daemons, timers, health managers, DNS managers, log managers,
  event buses or generic abstractions without a proven, documented need.
- Do not implement optional or "just in case" features.
- Prefer simple, observable, maintainable solutions that fit a constrained
  router (limited flash, RAM and CPU).

## 2. Language policy

All repository-authored content is English:

- Markdown documents, reports and audit records;
- source-code and documentation comments;
- Makefile, script and configuration comments;
- commit messages, branch names, pull request titles and descriptions;
- task reports and other persisted project artifacts.

Agent replies and progress reports addressed directly to the owner are Russian.
Product localization resources follow the product's explicit localization model;
documentation work must not change runtime UI strings.

## 3. Source of truth and conflict resolution

Resolve contradictions in this order:

1. The latest explicitly confirmed owner decision.
2. The decision register (`analysis/14-stage2-decisions.md`) and the current
   normative documents after checking their status.
3. Requirements, architecture and API contracts after verifying currency.
4. Earlier documents and reports — history only, when their decisions were
   superseded.

Rules:

- Mark replaced decisions as `superseded` and state what replaced them. Do not
  silently reinterpret earlier simplifications as mistakes.
- Never delete history, requirement IDs or scenario IDs, and never reuse a
  retired ID.
- A document header is not proof of currency; verify its active sections,
  tables, examples, schemas, API, ACL, UI and tests.
- When a requirement changes, update the traceability chain: overview →
  architecture → requirements → models and states → API/ACL → UI → test plan.
- Search for retired names, fields, modes, states and residual dependencies,
  not only for exact function names.
- If no owner decision exists, record an open question; do not present a guess
  as an approved requirement.
- `AGENTS.md` is not authority to rewrite normative documents outside a task.

## 4. Required reading

| Task category | Read first |
|---|---|
| Any task | This file, `analysis/00-README.md`, `analysis/14-stage2-decisions.md` |
| Architecture, components, lifecycle | `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/20-state-machines.md` |
| Traffic policy, Xray, DNS, UDP | `analysis/18-priority-model.md`, `analysis/20-state-machines.md` |
| API, ACL, ubus/rpcd | `analysis/12-stage2-ubus-api.md`, `analysis/52-runtime-integration-plan.md` §5–§6 |
| Data, paths, storage, logs | `analysis/13-stage2-data-models.md`, `analysis/52-runtime-integration-plan.md` §9 |
| Requirements and scope | `analysis/17-requirements-matrix.md`, `analysis/22-scope-v1.md` |
| Tests and acceptance | `analysis/23-test-plan.md`, `analysis/71-lifecycle-scripts-spec.md` |
| Build, packaging, release | `analysis/52-runtime-integration-plan.md`, `analysis/76-project-build-flags-audit.md` |
| Historical evidence | Reports `analysis/73-*.md`, `analysis/75-*.md`, `analysis/76-*.md` |

The local Freebuff Project Skill (`.freebuff/skills/`) is optional. It supports
the Windows → Git → WSL2 workflow but must never be a prerequisite for agents in
other environments. If it is unavailable, say so and follow this file.

## 5. Non-negotiable product and technical restrictions

- **Xray source (D-15).** Build only the full, unmodified upstream
  `XTLS/Xray-core` with the standard `main/distro/all` registry. Do not create a
  fork, local patches, a reduced registry or a Minimal variant. The product
  binary is `/usr/bin/xray`; names such as `Xray Full` are not used. D-04
  (VLESS+REALITY, VMess, Trojan in v1) is unchanged.
- **Xray version.** Tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`
  are approved. Never invent a SHA or present the Task 73 study as a verified
  router integration.
- **Build contract.** `CGO_ENABLED=0`; `-trimpath -buildvcs=false` and stripping
  apply to `vpnmand` only; the Go Build ID stays standard. `go 1.27.4` in
  `go.mod` is the minimum toolchain, not a ban on newer toolchains. Host and
  cross builds are separate contracts; see `analysis/76-*.md`.
- **Lifecycle ownership.** The chain is exactly
  `procd → vpnmand → Xray Manager → launcher → xray`. procd manages only
  `vpnmand`; no separate Xray init script, procd service, UCI switch, cron entry
  or bypass launcher.
- **Single Xray instance.** One managed process, guarded by `flock` in the
  launcher. An orphaned Xray is refused, never adopted or killed automatically.
- **Excluded from v1.** Blocklists/AdBlock, malware/phishing filtering, P4/User
  BLOCK, P0 as a subsystem, System Protected List, DNS Manager/Xray DNS/DoH/DoT,
  custom health or failover managers, server priority lists, traffic analytics,
  resource dashboards, extended notification channels, VPN IPv6 routing, custom
  log rotation. Do not reintroduce them in code, UI, API, models, dependencies,
  TODOs or requirements without a new owner decision.
- **Traffic model.** Always DIRECT outranks the device policy and the UDP
  allowlist; UDP defaults to DIRECT; only allowlisted ports are tunnelled; DNS is
  the standard router DNS. Do not add UDP `proxy/block/direct` modes or a
  default UDP/443 exception.
- **Server selection.** Standard Xray `observatory` and four strategies only
  (`random`, `roundRobin`, `leastPing`, `leastLoad`), with `fallbackTag` for VPN
  traffic and a manual override implemented by narrowing the balancer
  `selector`. No custom health state, retry loops or `SetOverrideTarget`.
- **Configuration and storage.** No `/etc/config/vpnmanager`. User settings live
  in `/etc/vpnmanager/settings.json`; paths, owners and migration rules are
  normative only in `analysis/52-*.md` §9 and `analysis/13-*.md`.
- **Logs.** Three files under `/var/log/vpnmanager/`, fixed 1 MB rotation
  threshold, one compressed copy, `copytruncate`, standard `logrotate`/`crond`.
  Do not claim `/var` is persistent storage.
- **Packaging.** One `vpnmanager` APK containing the project-built Xray, and a
  hard conflict with the external `xray-core` package; never auto-remove a
  foreign package.
- **Release gates.** Test Build → procd Integration Test → test operation →
  owner decision → Release Candidate → owner approval. No gate may be skipped
  or inferred from a successful build.

## 6. Security restrictions

- Never expose VLESS URIs, UUIDs, keys, subscription tokens or complete secret
  configurations in logs, UI errors, reports, fixtures, commits or screenshots.
- Sanitize provider errors and diagnostic export.
- Keep rpcd ACL least-privilege and consistent with the real API registry.
- The application ACL grants no direct UCI access; LuCI reads network data only
  through the application's own read-only ubus methods.
- Identity is SID-only: a valid rpcd SID is required, including for local root.
  UID/GID, `SO_PEERCRED`, ubus attributes and `req.acl.*` grant no authority.
- Treat loopback gRPC as a transport boundary, not authentication.

## 7. Device access and safety

- A target-router audit is read-only by default.
- Without explicit owner permission, do not change UCI, firewall/fw4/nftables,
  `fwmark`, `ip rule`, `ip route`, DNS/dnsmasq, interfaces, IPv6, installed
  packages or system services.
- Do not reboot, restart services, install or remove packages, or apply
  configurations without permission.
- For operations that need it, use the approved SSH access path from the
  project skill or the task; never store credentials in the repository.
- Report the exact commands and their real output; mark unverified steps as
  unverified.

## 8. Task execution and reporting

Before editing:

1. Read this file, the relevant normative documents and the optional skill.
2. Inspect the repository root, branch, HEAD, `git status` and untracked files.
3. Separate normative sources from historical reports.
4. Trace the affected requirements, models, states, API, ACL, UI and scenarios.
5. Define the minimum change set and its dependencies.

During work:

- Do not reformat or overwrite unrelated files.
- Preserve each file's encoding and line endings unless the task requires a
  format change.
- Do not apply patches blindly; verify the base commit and context.
- Do not widen approved architecture silently; stop and describe a conflict.
- Do not add dependencies, background jobs or states without justification.

After work, run the relevant unit, integration and configuration checks plus
`git diff --check`; verify retired names, duplicate JSON keys, REQ/scenario
links, API/ACL/UI consistency and requirement traceability. For routing and
Xray, verify the resulting rule semantics, not just generated JSON. Never claim
a check ran when it is only described in a test plan.

Reports must state the base HEAD, changed files, commands and actual results,
unverified items, known risks, and SHA-256 of transferred artifacts if any.

Status vocabulary — never merge these levels:

`architecturally approved` → `documented` → `implemented` → `build passed` →
`verified in test environment` → `verified on target router`.

One document, static analysis, a clean `git diff --check` or upstream
documentation never raises a status.

## 9. Git workflow

- `main` is the only permanent branch. Use one active task branch
  `task-<number>-<short-name>` created from current `origin/main`.
- Do all task changes in that branch; never commit task work directly to
  `main`.
- After the task passes review, merge with history preserved (`--no-ff`), push
  `main`, and verify local and remote `main` match.
- Do not use force push, force delete, history rewriting, `reset` that loses
  user changes, or deletion of `main`, tags or commits.
- Do not delete a task branch until its commits are reachable from
  `origin/main`. Delete it only with the owner's authorization.
- The `task-72-lifecycle-implementation` branch and its protection rules are
  untouchable. Do not delete the preserved Task 76 branch.
- Owner authorization covers Git operations for that task only.

## 10. Quality criterion

A solution fits the project when it uses a standard mechanism where one exists,
does not revive excluded features or states, adds no unnecessary daemons, loops,
managers or dependencies, stays consistent with requirements, architecture,
API, ACL, UI, models and tests, handles secrets and limited storage safely,
changes nothing outside the permitted boundary, and reports its verification
status honestly.
