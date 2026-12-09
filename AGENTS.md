# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

Operating rules only. This file does not replace the normative specifications; it
says where they live and how to work.

## Project Skill

Skills are part of the workflow; they do not replace these rules.

- For every task, determine which available Skills apply to the work and use the
  ones that do.
- The project skill `openwrt-development-workflow` is mandatory for development
  and maintenance tasks whenever it is available in the agent's environment. It
  defines the Windows → Git → WSL2 workflow, the SDK build and verification
  steps, and the Git and router limits; read it before the actions it governs and
  follow it.
- Actual location in this workspace, verified by filesystem inspection:
  `.freebuff/skills/openwrt-development-workflow/SKILL.md`. Locate a skill by
  inspecting the workspace; never assume its path. `.freebuff/` is git-ignored
  and untracked, so the skill is not repository content: do not commit it, do not
  create a second copy and do not relocate it without an owner decision.
- A Skill does not replace this file or the normative documents and does not
  override the owner's direct instructions, approved decisions or these
  restrictions. Where they differ, the owner's decision and this file win.
- If a Skill required for the task is unavailable, tell the owner before doing
  the work that needs it; do not silently substitute a workflow of your own.
- Do not declare unrelated Skills mandatory for a task.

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

### Prefer platform-native mechanisms

Before proposing or implementing a new daemon, manager, supervisor, timer, process
lifecycle script, abstraction or dependency, identify whether the target platform or
an existing project component already provides a suitable mechanism.

- Check the official documentation and actual capabilities of the exact versions used
  by the project.
- Establish which requirements the existing mechanism covers and identify any concrete
  gaps or limitations.
- If it covers the requirements, use it instead of creating a parallel implementation.
- Build a custom mechanism only when specific requirements cannot be met by the
  existing mechanism, and document the reason before implementation.
- Apply this rule across OpenWrt, Linux, WSL2, Xray, build and test infrastructure, and
  development tools.
- Do not assume that a component's availability means it is suitable; verify
  integration, lifecycle, failure handling and recovery behaviour.

**Quality criterion.** Prefer a standard mechanism where one exists, revive no
excluded feature or state, add no unnecessary component, and stay inside the
permitted boundary.

## 2. Language policy

All repository-authored content is English: Markdown documents, reports and audit
records; source-code and documentation comments; Makefile, script and
configuration comments; commit messages, branch and pull request names; task
reports and other persisted project artifacts. Do not write repository content in
Russian.

Owner task statements, agent instructions and acceptance criteria are Russian;
agent replies and task reports to the owner in chat are Russian. A report saved
in the repository is repository content and follows the English rule above.
Product localization follows the product's explicit model; documentation work
must not change runtime UI strings.

### Code and comment language

All Go source code comments, including inline comments, doc comments and
exported API documentation, must be written in English. Russian comments in Go
files are prohibited.

Keep identifiers, log messages, error messages, test names and other
repository-authored technical text in English, except for explicitly approved
localized UI strings or user-facing content.

When modifying existing Go files, do not introduce Russian comments. Convert any
Russian comments touched by the change to English. Do not perform unrelated mass
rewrites solely to change comment language.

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

The project skill and its required use are defined in the Project Skill section
above; it is mandatory where it applies and is not optional for those tasks.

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

Before designing or implementing a new mechanism, complete the platform-native
capability check from §1. Do not start implementation while this choice is unresolved.
If the task requires a custom solution, state the specific gap in the existing platform
mechanisms and why they cannot be used or extended.

Before editing: read this file, the applicable Project Skills and the relevant
normative documents; inspect the repository root, branch, HEAD, `git status` and
untracked files; separate normative sources from historical reports; trace the
affected requirements, models, states, API, ACL, UI and scenarios; define the
minimum change set and its dependencies.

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

## Documentation governance

Documentation is part of the task, not a follow-up.

- **Scope of a change.** Any change to requirements, architecture, API, models,
  states, behaviour, security, UI, tests or build requires an assessment of the
  affected documentation. Do not finish a task with implemented changes while the
  corresponding normative documents remain outdated. Update documentation and
  implementation in the same task and branch unless the owner explicitly
  separated them. If no documentation change is required, say so in the report
  and why.
- **Where a decision and a requirement live.** In this order: record the owner
  decision in `analysis/14-stage2-decisions.md` with its status and what it
  supersedes; reflect its content in the profile normative document; update the
  requirement and its traceability in `analysis/17-requirements-matrix.md`;
  update the architecture, API, ACL, UI, state and runtime contracts in their own
  documents; update verifiable conditions and scenarios in
  `analysis/23-test-plan.md`. Use these existing documents and registers; do not
  create parallel registers, summaries or new sources of truth. This file keeps
  only general operating rules and references, never technical specifications.
- **Consistency.** Before finishing, find every dependent document and
  cross-reference and search for outdated wording, examples, tables, JSON,
  schemas, API/ACL entries and test scenarios, including retired names and
  residual dependencies. Update the whole affected chain rather than one obvious
  file, and check that owner decisions, requirements, architecture, implementation
  and tests do not contradict each other. Keep the rules of §3: never delete
  history, requirements, scenarios or identifiers; mark replaced provisions
  `superseded` and state what replaced them.
- **Status and evidence.** Keep the status levels of §7 separate; no single
  document, static analysis, clean whitespace check or agent report raises a
  status. A technical claim that depends on a third-party version must cite the
  exact version and commit of the primary source, and must distinguish support in
  the documentation, presence in the source and actual behaviour on the target
  device. Reports and experiment results are evidence; they do not become
  normative requirements or owner decisions by themselves.
- **Check before completion.** Verify the currency of the changed documents,
  consistency of links and of REQ and scenario identifiers, absence of outdated
  active wording, agreement with approved decisions, correct statuses and primary
  source references, and run `git diff --check`. The report lists the changed
  documents, the checks run, unverified statements and any remaining
  contradictions.

## 8. Git workflow

`main` is the only permanent branch and contains accepted changes only. `work` is the
only active task branch: exactly one task may be active at a time, and no new task
starts while the previous one is unaccepted or unresolved. Before starting a task, run
the Git preflight below and then synchronize `work` with the latest `origin/main`; do
not create a parallel task branch. All changes, tests, fixes and the independent audit
for that task happen in `work`. The agent performs the Git operations the task requires:
commits, pushing `work`, opening a pull request when one is required, and verifying the
pushed result.

- Git preflight before a new task: verify that `work` exists, that its working tree is
  clean apart from known and explicitly preserved unrelated files, that it has no
  unexpected commits and no divergence, and that it can be synchronized with the latest
  `origin/main` safely. If `work` is dirty, carries unexpected changes or commits, has
  diverged, or cannot be fast-forwarded, stop and report the exact state to the owner.
  Never reset, overwrite, discard, force-update or delete anything to make the branch
  appear ready.
- Open a pull request only when the task, the owner or a mandatory repository
  workflow requires it. A pull request is not a completion condition: the pushed
  branch preserves the changes, and independent review can be performed directly
  on that branch.
- After implementation, audit the result independently and fix the findings in
  `work`. Then report the result and wait for the owner's explicit acceptance.
- Passing review, with or without a pull request, does **not** authorize a
  merge. Merging into `main` requires a successful audit and the owner's explicit
  acceptance of that task. Acceptance authorizes merging that reviewed task only; it
  does not authorize branch or worktree cleanup.
- Merge with history preserved (`--no-ff`), push `main`, and verify that local `main`
  equals `origin/main`.
- After a successful merge, align `work` with the updated `main` by fast-forward
  only. If `work` cannot be fast-forwarded safely or its state is ambiguous, stop and
  ask the owner; never reset, force-update, overwrite or delete `work` automatically.
- Deleting or recreating `work`, removing worktrees and any other destructive cleanup
  require separate explicit owner authorization.
- If a task is interrupted or rejected, preserve `work` and its contents.
- Never force push, force delete, rewrite history, bypass branch protection, or use a
  `reset` that loses user changes without explicit authorization. Never delete `main`,
  tags or commits. Never perform a destructive Git operation automatically.
- Preserve unrelated untracked files, patches and worktrees; a task does not remove
  them.
