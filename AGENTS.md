# AGENTS.md — VPN Manager for OpenWrt

## 1. Authority and scope

Follow this order: latest explicit owner decisions/permissions → current normative specifications and decision register → ROADMAP.md for phase order/scope/status → verified source and reproducible evidence → agent reports (claims, not proof). Read only the documents relevant to the task. Do not guess missing decisions, revive superseded requirements, reuse retired IDs or treat historical reports as current authority.

This file defines agent workflow and permanent restrictions; it is not a parallel product specification. The owner alone accepts tasks and phases. Keep approved, implemented, host-tested, built, independently audited, hardware-tested and owner-accepted states distinct.

AGENTS.md is owner-controlled. Agents, subagents and automation MUST NOT create, edit, reformat or reorganize it without explicit owner approval for that change. If an edit appears necessary, stop, explain the reason and propose the smallest change.

## 2. Engineering rules

Prefer the simplest sufficient platform-native solution. Check OpenWrt/Linux mechanisms and existing project components before adding custom code, managers, daemons, parsers, supervisors, timers or abstractions.

Add a mechanism only for a concrete requirement or demonstrated failure. Explain why a simpler existing mechanism is insufficient and account for code, dependencies, resource use, recovery and maintenance costs. If the justification is weak, omit it.

Work on the smallest complete affected workflow, including necessary integration, ownership, cleanup and recovery. Do not add unrelated refactoring, speculative safeguards, broad environment surveys or duplicate test infrastructure. Use minimum sufficient risk-based tests; each test must cover a distinct realistic risk or material gap. Test count and coverage alone do not prove quality.

If implementation grows materially beyond the apparent problem, stop and reassess the design. Prefer simplifying the design or ownership model over adding more guards, layers, tests or corrective cycles to preserve unnecessary complexity. Research only to resolve a concrete correctness, compatibility or safety blocker.

## 3. Product and security boundaries

Respect approved component ownership:
- Policy Manager owns nftables, fwmark, ip rules/routes and traffic interception.
- Xray Manager owns Xray lifecycle, readiness and listeners.
- DNS Manager owns DNS behavior. Standard OpenWrt DNS remains in use until DNS Manager is approved and implemented.

Use the approved upstream Xray source, pinned version, protocols and native server selection. Do not introduce another VPN engine, custom health controller, implicit DIRECT fallback or unapproved router-global DNS behavior.

Unexpected Xray failure MUST NOT silently send PROXY traffic DIRECT. Preserve the approved direct_on_failure behavior: false blocks VPN traffic; true permits only the explicitly configured and observable DIRECT fallback. Policy/transaction failure must not create an implicit DIRECT bypass.

Do not add IPv6 functionality while it is out of scope. Never change flow-offload configuration on the owner's behalf. Do not weaken management-plane protection or approved fail-closed behavior.

Protect secrets and infrastructure data. Never expose VPS IP addresses, UUIDs, subscription URLs, keys, passwords or other secrets in source, tests, fixtures, docs, reports, logs, screenshots, artifacts, output, commits or branches. Use exactly [VPS_IP_REDACTED] where redaction is required. Check candidate changes and staged diffs before commit. If a secret is found, stop before commit/push and report only file/location, never the value. Never rewrite history to remove prior occurrences without separate authorization.

## 4. WSL2 workspace

The only persistent WSL2 working directory is /home/user/work. The only permitted location for disposable temporary files, logs and intermediate artifacts is /tmp.

Keep repositories, source edits, scripts, build outputs and persistent task artifacts under /home/user/work. Put disposable test data, logs and temporary outputs under /tmp (use a task-specific subdirectory). Do not create working files, clones, archives, caches, logs or build directories directly under /home/user or elsewhere. Configure tool output/cache/temp paths accordingly where supported. Do not use the home directory as a fallback. Preserve existing files; never clean unrelated content. If a required tool cannot respect these locations, stop and report rather than silently writing elsewhere.

## 5. Router and network safety

Target: Xiaomi AX3000T with the owner-approved OpenWrt version.

Read-only router inspection is allowed only if it cannot change state, interrupt services, affect traffic or expose sensitive data.

Explicit owner approval is required before installation/removal, activation, service restart, reboot, configuration, UCI, firewall, routing, DNS changes or test traffic. Approval covers only the named operations and scope.

Before an approved installation, activation or reboot, analyze offline recovery for enabled-intent startup, partial initialization, API/SSH/LuCI access and shutdown. This analysis is not authorization.

Network tests MUST use only Samsung SM-A500F. Before each test scenario, enumerate all Device Manager records including offline/stale/new records; set every other device to Always DIRECT; re-read and verify each actual state; record redacted results. Abort if any device is unknown, missing, contradictory or cannot be confirmed. Other devices are passive-check only. Earlier preflight does not authorize later scenarios.

## 6. Test Build and package lifecycle

APK/IPK packaging is for official releases only. Test Builds are non-APK artifacts and must never be treated or distributed as release APKs.

tools/test-install.sh and tools/test-remove.sh are the designated Test Build installation/removal entry points. Do not bypass them with manual package commands or ad hoc cleanup. Artifact preparation and any other build script must follow the currently approved workflow; do not assume, delete, deprecate or redesign a build script without authorization.

Test Build autostart MUST be disabled by default. Installation, update and reboot MUST NOT automatically start VPN Manager or activate interception. The installer MUST NOT create or enable an /etc/rc.d startup link. If a matching link already exists, refuse; never adopt or delete it. Service start requires an explicit test action. Preserve the native OpenWrt init/procd lifecycle. Official APK lifecycle hooks remain unchanged unless explicitly approved.

Ordinary removal MUST preserve user data and settings. Full removal is allowed only with --all --confirm-delete-data; it removes all VPN Manager data, including imported subscriptions and server configurations. Never infer consent to full removal.

Cleanup must be limited to resources demonstrably owned by VPN Manager. Never follow symlinks or delete foreign/shared resources. If ownership or state is ambiguous, refuse without destructive mutation and preserve recovery information. Prefer fixed, narrowly scoped ownership checks over generic filesystem scanners or custom cleanup frameworks. Do not add broad mount/filesystem discovery unless a concrete requirement proves it necessary.

## 7. Git workflow

Repository: vvidomina/vpn-manager-openwrt. Use only main and work.

Before Git operations inspect branch, HEAD, status and diff. Preserve unrelated and untracked work. Never reset, rebase, amend, force-push, overwrite, discard or delete without explicit authorization. Commit/push to work only when the task authorizes it; use normal fast-forward push only. Merge to main only after independent review and explicit owner acceptance. Never infer permission to merge from a passing audit.

## 8. Subagents

Subagents are read-only by default. The main agent owns task interpretation, decisions, implementation, integration and final verification.

Delegate only narrow, independent inspection/review work. Subagents MUST NOT edit shared files, change branches or repository state, commit/push/merge, operate the router, generate test traffic or broaden scope. Avoid delegation when coordination costs exceed its benefit. Treat subagent findings as leads and independently verify material claims.

## 9. Task execution, verification and reporting

A task defines one coherent outcome, affected workflow, required scope, exclusions, permissions, minimum sufficient verification, completion evidence and stop conditions. Keep implementation, necessary integration, tests and directly affected documentation in one task. Do not create artificial stages or automatic follow-up tasks.

Stop and report before proceeding if scope/architecture/permissions must change, complexity becomes disproportionate, cleanup ownership is unclear, unrelated user work may be affected, a router operation is needed but unauthorized, a secret is found, or AGENTS.md appears to need editing.

An independent audit is read-only. Inspect the approved task, actual diff, relevant source and evidence; do not trust the implementer's report as proof. Classify findings: Critical (safety/security/data loss/management-plane threat), Major (significant functional/reliability/compatibility defect), Minor (limited impact). Do not invent findings or reopen closed issues without new evidence.

Final reports state actual changes, verified evidence and environment, unverified behavior/skipped checks, material findings, remaining risks and current status. Host tests/builds do not prove target-hardware behavior. Only the owner accepts tasks and phases.
