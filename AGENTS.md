# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

Operating rules only. This file does not replace the normative specifications; it
says where they live and how to work.

## 1. Product purpose and core principles

VPN Manager is a simple, mobile-VPN-like manager for OpenWrt. The user adds a
subscription, performs one clear action to start the VPN, and the program
configures the required components, routing and standard OpenWrt DNS within the
approved architecture. The application uses the standard OpenWrt DNS
configuration; it does not introduce a project-owned DNS subsystem or a separate
DNS manager. Technical complexity must stay inside the product.

- Do not promise that every service works with every subscription or network.
- Use standard OpenWrt and Xray mechanisms before proposing new ones.
- Do not add daemons, timers, health managers, DNS managers, log managers, event
  buses or generic abstractions without a proven, documented need.
- Implement no optional or "just in case" features; prefer simple, observable,
  maintainable solutions that fit a constrained router (limited flash, RAM, CPU).

**Quality criterion.** Prefer a standard mechanism where one exists, revive no
excluded feature or state, add no unnecessary component, and stay inside the
permitted boundary.

## 2. Language policy

All repository-authored content is English: Markdown documents, reports and audit
records; source-code and documentation comments; Makefile, script and
configuration comments; commit messages, branch and pull request names; task
reports and other persisted project artifacts.

Agent replies to the owner are Russian. Product localization follows the
product's explicit model; documentation work must not change runtime UI strings.

## 3. Source of truth and conflict resolution

Resolve contradictions in this order:

1. The latest explicitly confirmed owner decision.
2. The decision register (`analysis/14-stage2-decisions.md`) and the current
   normative documents after checking their status.
3. Requirements, architecture and API contracts after verifying currency.
4. Earlier documents and reports — history only, when superseded.

Rules:

- Mark replaced decisions as `superseded` and state what replaced them; do not
  reinterpret earlier simplifications as mistakes. Never delete or reuse a
  requirement, scenario or retired ID.
- Document type and currency are independent properties
  (`analysis/00-README.md` §3), and a document header is not proof of currency:
  verify its active sections, tables, examples, schemas, API, ACL, UI and tests.
- When a requirement changes, update the traceability chain: overview →
  architecture → requirements → models and states → API/ACL → UI → test plan.
- Search for retired names, fields, modes, states and residual dependencies, not
  only for exact function names. With no owner decision, record an open question;
  never present a guess as an approved requirement.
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
the Windows → Git → WSL2 workflow but must never be a prerequisite elsewhere; if
unavailable, say so and follow this file.

## 5. Non-negotiable restrictions

Each restriction is defined normatively in the named document; do not restate it.

- **Xray source (D-15).** Only the full, unmodified upstream `XTLS/Xray-core`
  with the `main/distro/all` registry; no fork, patch, reduced registry or
  Minimal variant. Version and commit: `analysis/14-*.md` §12,
  `analysis/76-*.md` §13. Never invent a SHA; Task 73 is not verified router
  integration.
- **Protocols (D-04).** VLESS+REALITY, VMess and Trojan only
  (`analysis/14-*.md`); do not narrow or widen the set without an owner decision.
- **Lifecycle and singleton.** The only chain is
  `procd → vpnmand → Xray Manager → launcher → xray`, and procd manages only
  `vpnmand`: no separate Xray init script, procd service, UCI switch, cron entry
  or bypass launcher. One managed Xray process; an orphaned Xray is refused,
  never adopted or killed. See `analysis/52-*.md` §7–§8, `analysis/71-*.md` §4.
- **Traffic and server selection.** Always DIRECT outranks device policy and the
  UDP allowlist; UDP defaults to DIRECT and only allowlisted ports are tunnelled,
  with no UDP modes or default port exceptions. Server selection uses only the
  standard Xray observatory and the model in `analysis/18-*.md` §3–§7; no custom
  health state, retry loop or other override.
- **Storage and logs.** No `/etc/config/vpnmanager`. Paths, owners, limits,
  migration and log rotation are normative only in `analysis/13-*.md` and
  `analysis/52-*.md` §9. `/var` is not persistent storage.
- **Build contract.** Flags, `CGO_ENABLED`, toolchain requirement and the
  host/cross split are normative only in `analysis/76-*.md` §13. The `go`
  directive is a minimum toolchain floor, not a ban on newer toolchains.
- **Packaging.** One `vpnmanager` APK with the project-built Xray, in hard
  conflict with the external `xray-core` package; never auto-remove a foreign
  package. See `analysis/52-*.md` §11, `analysis/71-*.md` §8.
- **Excluded from v1.** Do not reintroduce anything that `analysis/22-*.md` §5
  places outside v1 — feature, subsystem or residual dependency — in code, UI,
  API, models, dependencies, TODOs or requirements, without an owner decision.
- **Release gates.** Test Build → procd Integration Test → test operation →
  owner decision → Release Candidate → owner approval; never skip a gate or infer
  it from a successful build (`analysis/23-*.md`).

## 6. Security and device safety

- Never expose VLESS URIs, UUIDs, keys, subscription tokens or complete secret
  configurations in logs, UI errors, reports, fixtures, commits or screenshots;
  sanitize provider errors and diagnostic export.
- Keep the rpcd ACL least-privilege and consistent with the real API registry.
  The application ACL grants no direct UCI access; LuCI reads network data only
  through the application's own read-only ubus methods.
- Identity is SID-only: a valid rpcd SID is required, including for local root.
  UID/GID, `SO_PEERCRED`, ubus attributes and `req.acl.*` grant no authority.
  Loopback gRPC is a transport boundary, not authentication.
- A target-router audit is read-only by default. Without explicit owner
  permission, do not change UCI, firewall/fw4/nftables, `fwmark`, `ip rule`,
  `ip route`, DNS/dnsmasq, interfaces, IPv6, packages or services; do not
  reboot, restart services, install/remove packages or apply configurations.
- Use the approved SSH access path from the project skill or the task; never
  store credentials in the repository. Report exact commands and real output,
  and mark unverified steps as unverified.

## 7. Task execution, verification and reporting

Before editing: read this file, the relevant normative documents and the optional
skill; inspect the repository root, branch, HEAD, `git status` and untracked
files; separate normative sources from historical reports; trace the affected
requirements, models, states, API, ACL, UI and scenarios; define the minimum
change set and its dependencies.

During work, do not reformat or overwrite unrelated files; preserve encoding and
line endings unless the task requires a change; verify the base commit and context
before applying a patch; do not widen approved architecture silently — stop and
describe the conflict; and add no dependency, background job or state without
justification.

After work, run the relevant unit, integration and configuration checks plus
`git diff --check`; verify retired names, duplicate JSON keys, REQ/scenario
links, API/ACL/UI consistency and requirement traceability. For routing and
Xray, verify the resulting rule semantics, not just generated JSON. Never claim
a check ran when it is only described in a test plan.

Reports must state the base HEAD, changed files, commands and actual results,
unverified items, known risks, and SHA-256 of transferred artifacts if any.

Status vocabulary — never merge these levels: `architecturally approved` →
`documented` → `implemented` → `build passed` → `verified in test environment` →
`verified on target router`. No document, static analysis, clean whitespace
check or upstream documentation raises a status.

## 8. Git workflow

`main` is the only permanent branch. Create one active task branch
`task-<number>-<short-name>` from current `origin/main` and do all task work in
it; never commit task work directly to `main`. The agent performs the Git
operations a task requires on its own: creating the task branch, commits,
pushing that branch, opening a pull request when one is required, and verifying
the pushed result.

- Open a pull request only when the task, the owner or a mandatory repository
  workflow requires it. A pull request is not a completion condition: the pushed
  branch preserves the changes, and independent review can be performed directly
  on that branch.
- Passing review, with or without a pull request, does **not** authorize a
  merge. Merging into `main` requires the owner's explicit confirmation for that
  task and that merge.
- Deleting any branch requires a separate explicit owner authorization. It is
  never part of task completion, and the current task branch is not deleted
  automatically after the task ends.
- Never force push, force delete, rewrite history, bypass branch protection, or
  use a `reset` that loses user changes. Never delete `main`, tags or commits.
- The `task-72-lifecycle-implementation` branch and its protection rules are
  untouchable. The preserved Task 76 branch and the Task 77 branch must not be
  deleted or rewritten without separate owner authorization.
- When the owner confirms a merge, merge with history preserved (`--no-ff`), push
  `main`, and verify that local and remote `main` match.
