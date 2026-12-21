# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

Operating rules only. This file does not replace normative specs; it states where
they live and how to work. Technical values live in canonical docs.

## 1. Purpose and governing principles

VPN Manager is a simple, mobile-VPN-like manager for OpenWrt. The user adds a subscription, performs one clear action to start the VPN, and the program configures components, routing and DNS policy within the approved architecture. DNS management is an approved v1 component scheduled for Phase 7, after Phase 6 Routing & Policy Manager; it is not a deferred or post-release feature. Technical complexity stays inside the product.

- Do not promise every service works with every subscription or network. Use standard OpenWrt and Xray mechanisms before proposing new ones. No daemons, timers, health managers, log managers, event buses or generic abstractions without a proven, documented need. A DNS Manager is approved for Phase 7, but any custom DNS daemon, DoH client, timer or dependency still requires a documented platform-capability gap. No optional or "just in case" features; prefer simple, observable, maintainable solutions for a constrained router.

### Platform-native mechanisms

Before proposing or implementing a new daemon, manager, supervisor, timer, process lifecycle script, abstraction or dependency, check whether the target platform or an existing project component already provides a suitable mechanism. Identify it, check official docs and exact-version capabilities, identify covered and unmet requirements, use the existing mechanism if it satisfies the requirements, and propose a custom mechanism only for a documented gap.

## 2. Skills and required context

Skills are part of the workflow; they do not replace these rules.

- For every task, determine which available Skills apply and use the ones that
  do.
- The project skill `openwrt-development-workflow` is mandatory for development
  and maintenance tasks when available. It defines the Windows → Git → WSL2
  workflow, SDK build and verification steps, and Git and router limits. Read it
  before the actions it governs.
- Actual location, verified by filesystem inspection: `.freebuff/skills/openwrt-development-workflow/SKILL.md`. Locate a skill by inspecting the workspace; never assume its path. `.freebuff/` is git-ignored and untracked: do not commit, copy or relocate it without an owner decision.
- A Skill does not replace this file or normative docs and does not override
  owner instructions, approved decisions or these restrictions. Where they
  differ, the owner's decision and this file win.
- If a required Skill is unavailable, tell the owner before doing the work that
  needs it; do not silently substitute your own workflow.
- Do not declare unrelated Skills mandatory.

### Required reading

Every task: read this file and `analysis/00-README.md`. For Roadmap work, read
the relevant Roadmap section. Read the decision register
(`analysis/14-stage2-decisions.md`) when a decision, conflict or scope boundary
is relevant. Read only normative documents directly related to the active task.
Read historical reports only when their evidence is necessary for a specific
check. Use applicable project Skills when available and relevant. Do not make
unrelated Skills mandatory. Do not load all project documents by default.

Before editing, inspect the repository root, branch, HEAD, `git status` and
untracked files; separate normative sources from historical reports.

Read first by task: any task — this file, `analysis/00-README.md`; architecture/components/lifecycle — `analysis/10`, `11`, `20`; traffic policy/Xray/DNS/UDP — `analysis/18`, `20`; API/ACL/ubus/rpcd — `analysis/12`, `analysis/52` §5–§6; data/paths/storage/logs — `analysis/13`, `analysis/52` §9; requirements/scope — `analysis/17`, `analysis/22`; tests/acceptance — `analysis/23`, `analysis/71`; build/packaging/release — `analysis/52`, `analysis/76` §13; historical evidence — only when needed.

`analysis/76` is partially current: §1–§12 historical audit evidence; §13 holds the active build contract. Treat §13 as normative. Do not classify the whole document as historical.

## 3. Language and sources of truth

### Language policy

- All new repository-authored documentation, reports, audit records, task specs and persisted project artifacts must be written in English. Codex task instructions and acceptance criteria must be written in English. Responses and explanations addressed to the owner in chat must be written in Russian. Existing legacy documents may remain in their current language; do not mass-translate or rewrite unrelated documents.
- Code identifiers, comments, logs, errors and technical text must be in English, except explicitly approved product localization. Do not change runtime UI strings as part of documentation work.
- All Go source comments must be in English; Russian comments in Go files are prohibited. Keep identifiers, log messages, error messages, test names and technical text in English, except approved localized UI strings. When modifying existing Go files, do not introduce Russian comments; convert touched Russian comments to English.

### Source of truth and conflict resolution

Resolve contradictions in this order: (1) latest explicitly confirmed owner decision; (2) decision register (`analysis/14`) and current normative docs after checking status; (3) requirements, architecture and API contracts after verifying currency; (4) earlier documents and reports — history only, when superseded.

Rules: mark replaced decisions `superseded` and state what replaced them; do not reinterpret earlier simplifications as mistakes. Never delete or reuse a requirement, scenario or retired ID. Document type and currency are independent (`analysis/00-README.md` §3). With no owner decision, record an open question; never present a guess as an approved requirement. `AGENTS.md` is not authority to rewrite normative documents outside a task.

## 4. Security and non-negotiable restrictions

Each restriction is defined normatively in the named document; do not restate
it as a technical specification.

- **Xray source (D-15).** Only full, unmodified upstream `XTLS/Xray-core` with `main/distro/all`; no fork, patch, reduced registry or Minimal. Version and commit in `analysis/14` §12 and `analysis/76` §13.
- **Protocols (D-04).** VLESS+REALITY, VMess, Trojan and Hysteria2 only (`analysis/14`). Xray JSON is accepted only as parsed input converted to the typed model; it is never executed or passed through (`analysis/14` D-04, `analysis/22` §5).
- **Lifecycle and singleton.** Only chain `procd → vpnmand → Xray Manager → launcher → xray`; procd manages only `vpnmand`. One managed Xray process; orphaned Xray refused, never adopted or killed. See `analysis/52` §7–§8, `analysis/71` §4.
- **D-16.** Unexpected Xray child termination does not trigger automatic Xray restart; `vpnmand` stays available for diagnostics.
- **Traffic and server selection.** Always DIRECT outranks device policy and UDP allowlist; UDP defaults DIRECT, only allowlisted ports tunnelled. Server selection uses standard Xray observatory and model in `analysis/18` §3–§7.
- **Storage and logs.** No `/etc/config/vpnmanager`. Paths, owners, limits,
  migration, rotation normative in `analysis/13` and `analysis/52` §9. `/var`
  is not persistent.
- **Build contract.** Flags, `CGO_ENABLED`, toolchain and host/cross split normative in `analysis/76` §13. `go` directive is a minimum floor.
- **Packaging.** One `vpnmanager` APK with project-built Xray, hard conflict with external `xray-core`; never auto-remove a foreign package (`analysis/52` §11, `analysis/71` §8).
- **Excluded from v1.** Do not reintroduce anything `analysis/22` §5 places outside v1 without an owner decision.
- **Release gates.** Test Build → procd Integration Test → test operation → owner decision → Release Candidate → owner approval; never skip a gate or infer from a build (`analysis/23`).
- **Authorization.** SID-only: valid rpcd SID required including local root.
  UID/GID, `SO_PEERCRED`, ubus attributes and `req.acl.*` grant no authority.
  Loopback gRPC is transport, not authentication.

- **No secrets** in logs, reports, screenshots, commits or diagnostics.
- **No unauthorized access** to UCI, firewall, routing, DNS or other
  system-owned resources.
- **Fail-closed** behaviour and predictable recovery.
- **No IPv6 policy, IPv6 Guard or IPv6 tests** in v1.
- **DNS Manager is approved for Phase 7** (v1). It owns DNS policy, DNS configuration and DNS runtime responsibilities only. Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables; DNS Manager must not become a competing network-policy owner. It does not restore Blocklists, AdBlock, Malware/Phishing filtering, DNS filtering, FakeIP or IPv6. DNS Manager implementation still requires a separate authorized task. The Phase 6 routing/DNS integration contract must be defined before routing implementation is finalized.
- **No Blocklists, AdBlock, Malware/Phishing filtering** or other v1-excluded
  features.

## 5. Task execution, verification and reporting

### Task execution efficiency

- Aim to complete one Roadmap task per working day. Keep related preparation, implementation, tests, documentation and audit in one coherent task. Determine the sufficient evidence scope before starting. Do not repeat completed checks without new technical grounds; reuse valid evidence when implementation and environment have not changed. Fix mandatory findings within the current task when in scope. Do not expand scope for optional improvements. Analysis, documentation volume or activity alone do not constitute completion. The one-task-per-day target must never weaken security, reliability, testing or acceptance criteria.

### Authorization and scope

- Architecture approval does not authorize implementation.
- Code changes require explicit owner authorization and a defined task scope. Router operations require explicit authorization for the exact operation and environment. A task authorizes only operations explicitly included in its scope. Never infer permission to install packages, change configuration, restart services, reboot, run target tests or alter network state. The owner retains control of router test windows and test processes. Do not interrupt, stop or modify an owner-run test unless explicitly authorized.

Before designing or implementing a new mechanism, complete the platform-native capability check from §1; do not start implementation while this choice is unresolved; if a custom solution is required, state the specific gap. Before editing: read this file, applicable Project Skills and relevant normative docs; inspect repo root, branch, HEAD, `git status` and untracked files.

Status vocabulary — never merge these levels: specified/approved → documented → implemented → build-verified → integration-verified → test-env-verified → target-verified → release-verified. One status never implies the next. No document, static analysis, clean whitespace check or agent report raises a status.

## 6. Documentation governance

Documentation is part of the task, not a follow-up.

- **Scope of a change.** Any change to requirements, architecture, API, models, states, behaviour, security, UI, tests or build requires an assessment of affected documentation. Do not finish a task with implemented changes while corresponding normative documents remain outdated. Update documentation and implementation in the same task and branch unless the owner explicitly separated them.
- **Where a decision and a requirement live.** In this order: record the owner decision in `analysis/14`; reflect its content in the profile normative document; update the requirement and its traceability in `analysis/17`; update architecture, API, ACL, UI, state and runtime contracts in their own documents; update verifiable conditions and scenarios in `analysis/23`. Use existing documents and registers; do not create parallel registers, summaries or new sources of truth.
- **Consistency.** Before finishing, find every dependent document and cross-reference and search for outdated wording, examples, tables, JSON, schemas, API/ACL entries and test scenarios. Update the whole affected chain. Check that owner decisions, requirements, architecture, implementation and tests do not contradict. Keep §3 rules: never delete history, requirements, scenarios or identifiers; mark replaced provisions `superseded`.
- **Status and evidence.** Keep the status levels of §5 separate; no single document, static analysis, clean whitespace check or agent report raises a status. A technical claim depending on a third-party version must cite the exact version and commit of the primary source. Reports and experiment results are evidence, not normative requirements or owner decisions.
- **Check before completion.** Verify currency of changed documents, consistency of links and REQ/scenario identifiers, absence of outdated active wording, agreement with approved decisions, correct statuses and primary source references, and run `git diff --check`.

## 7. Git workflow

`main` is the only permanent branch and contains accepted changes only. `work` is the only active task branch: exactly one task may be active at a time, and no new task starts while the previous one is unaccepted or unresolved. Before starting a task, run the Git preflight below and synchronize `work` with the latest `origin/main`; do not create a parallel task branch. All changes, tests, fixes and the independent audit for that task happen in `work`.

- Git preflight before a new task: verify that `work` exists, its working tree is clean apart from known and explicitly preserved unrelated files, it has no unexpected commits or divergence, and it can be synchronized with the latest `origin/main` safely. If `work` is dirty, carries unexpected changes or commits, has diverged, or cannot be fast-forwarded, stop and report the exact state to the owner. Never reset, overwrite, discard, force-update or delete anything to make the branch appear ready.
- Open a pull request only when the task, the owner or a mandatory repository workflow requires it; a pull request is not a completion condition.
- After implementation, audit the result independently and fix the findings in `work`. Then report the result and wait for the owner's explicit acceptance.
- After completing the task and its independent audit, commit the task changes to work. Before pushing, verify the remote branch state. Push only with a normal fast-forward git push origin work. Never force-push.
- Passing review, with or without a pull request, does **not** authorize a merge. Merging into `main` requires a successful audit and the owner's explicit acceptance of that task. Acceptance authorizes merging that reviewed task only.
- Merge with history preserved (`--no-ff`), push `main`, and verify that local `main` equals `origin/main`.
- After a successful merge, align `work` with the updated `main` by fast-forward only. If `work` cannot be fast-forwarded safely or its state is ambiguous, stop and ask the owner; never reset, force-update, overwrite or delete `work` automatically.
- Deleting or recreating `work`, removing worktrees and any other destructive cleanup require separate explicit owner authorization.
- If a task is interrupted or rejected, preserve work, all task changes and unrelated untracked files. Do not reset, discard or clean them without explicit owner authorization.

- Never force push, force delete, rewrite history, bypass branch protection, or use a `reset` that loses user changes without explicit authorization. Never delete `main`, tags or commits. Never perform a destructive Git operation automatically.
