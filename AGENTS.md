# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

## 1. Authority, sources and ownership

Priority: latest explicit owner decisions and permissions → current normative documents and decision register → ROADMAP.md for phase order/scope/status → verified source/tests/builds → agent reports (claims, not proof). Read relevant documents, not the entire repository by default. Never guess missing decisions, revive superseded requirements, reuse retired IDs or treat historical reports as current authority. Mark replaced decisions superseded.

The owner alone accepts tasks and phases. Keep these states distinct: proposed, approved, implemented, host-tested, built, independently audited, hardware-tested and owner-accepted. One state never implies another. Phase 6 remains NOT ACCEPTED until the owner explicitly accepts it.

AGENTS.md defines workflow and permanent restrictions; it is not a parallel product specification and does not override normative documents. AGENTS.md is owner-controlled. Agents, subagents and automation MUST NOT create, edit, reformat or reorganize it without explicit owner approval for that change. If an edit appears necessary, stop, explain why and propose the smallest change.

Read the relevant sections of analysis/14 (decisions), ROADMAP.md and task-specific normative documents before work. Historical reports provide evidence/context only. Do not silently resolve conflicts by guessing.

## 2. Engineering principles

Prefer the simplest sufficient platform-native solution. Check existing OpenWrt/Linux mechanisms and project components before adding custom code, managers, daemons, parsers, supervisors, timers or abstractions.

Every added mechanism must address a concrete requirement or demonstrated failure. Explain why a simpler existing mechanism is insufficient and justify code, dependency, resource, recovery and maintenance costs. If not justified, omit it.

Define work as the smallest complete affected workflow, including necessary integration, ownership, cleanup and recovery. Do not expand into unrelated redesign, speculative edge cases, broad environment surveys or duplicate test infrastructure.

Use minimum sufficient risk-based tests. Each test must cover a distinct realistic risk or material gap. Test count and coverage alone do not prove quality. Reuse valid evidence when code and environment are unchanged; do not repeat checks without new technical grounds.

If implementation grows materially beyond the apparent problem, stop and reassess the design. Prefer removing unnecessary complexity or correcting the ownership model over adding guards, layers, tests or corrective tasks to preserve an overgrown design. Research only to resolve a concrete correctness, compatibility or safety blocker.

## 3. WSL2 workspace and temporary files

The only persistent WSL2 working directory is /home/user/work. The only permitted location for disposable temporary files, logs and intermediate artifacts is /tmp.

Keep repositories, source edits, scripts, build outputs, caches and persistent task artifacts under /home/user/work. Put disposable test data, logs and intermediate outputs under /tmp, preferably in a task-specific subdirectory. Do not create working files, clones, archives, logs, caches, build directories or other project artifacts directly under /home/user or elsewhere. Do not use the home directory as a fallback.

Configure tools' output, cache and temporary paths accordingly where supported. Preserve existing files; never clean unrelated content or perform broad cleanup. System files created/managed by the OS or package manager are outside this project-work restriction. If a tool cannot comply with these locations, stop and report rather than silently writing elsewhere.

## 4. Product architecture and non-negotiable restrictions

- Target: Xiaomi AX3000T with the owner-approved OpenWrt version. Use the approved Xray version (currently pinned v26.11.9), upstream source and native server selection.
- Xray source D-15: full upstream XTLS/Xray-core main/distro/all; no fork, patch or reduced/Minimal build.
- Approved protocols D-04: VLESS+REALITY, VMess, Trojan and Hysteria2 only. Parse Xray JSON into typed models; never execute or pass through unvalidated raw configuration.
- Lifecycle: procd → vpnmand → Xray Manager → launcher → xray. procd owns vpnmand only. One managed Xray process. Never adopt or kill foreign/orphan processes. Preserve the approved singleton/lock ownership model.
- Policy Manager owns nftables, fwmark, ip rules/routes and traffic interception. Xray Manager owns Xray lifecycle, readiness and listeners. DNS Manager owns DNS behavior. Standard OpenWrt DNS remains in use until DNS Manager is approved and implemented.
- TPROXY readiness must follow the approved contract: current Xray process sockets (TCP and UDP), active configuration and IP_TRANSPARENT=1 on both; fixed port 18081. Capture must exclude router-originated and LAN-to-LAN traffic. Preserve management-plane access.
- Unexpected Xray failure MUST NOT silently send PROXY traffic DIRECT. Preserve the approved direct_on_failure semantics: false blocks VPN traffic; true permits only the explicitly configured and observable DIRECT fallback. Policy/transaction failure must not create an implicit DIRECT bypass; preserve the last safe policy or approved emergency/degraded behavior.
- Do not introduce another VPN engine, custom health controller, implicit DIRECT fallback, unapproved router-global DNS behavior or automatic Xray restart/recovery not allowed by the current decisions.
- Preserve approved domainStrategy values AsIs, IPIfNonMatch and IPOnDemand. Use native Xray server selection.
- Flow Offload D-54: software and hardware offload must be disabled by the owner. The app warns/refuses Apply if enabled or unknown; it never changes UCI to disable it.
- IPv6 remains out of scope unless explicitly approved. Do not add IPv6 policy, interception or tests.
- Geodata and storage must follow current normative documents. Do not add /etc/config/vpnmanager; /var is non-persistent. Do not introduce DNS filtering, FakeIP, blocklists, IPv6 Guard, Quick Block, custom failover or other v1 exclusions without owner approval.
- DNS Manager is Phase 7. Do not implement router-global DNS interception/policy in Phase 6 unless explicitly approved by a current decision.
- Authorization follows the approved rpcd SID-only model; do not grant authority based on UID/GID, peer credentials or unapproved ACL/request attributes. Keep gRPC loopback-only.

## 5. Secrets and infrastructure data

Never expose VPS IPv4/IPv6 addresses, UUIDs, subscription URLs, keys, passwords or other secrets in source, tests, fixtures, docs, reports, logs, screenshots, artifacts, output, commits or branches. Use exactly [VPS_IP_REDACTED] where redaction is required.

Inspect candidate changed/untracked files before staging and staged diff before commit. If a secret is found, stop before commit/push and report only file and location, never the value. Never rewrite history or force-push to remove old occurrences without separate explicit owner authorization.

## 6. Router and network safety

Read-only router inspection is allowed only if it cannot change state, interrupt services, affect traffic or expose sensitive data.

Explicit owner approval is required before installation/removal/update, activation, service restart, reboot, configuration, UCI, firewall, routing, DNS changes, conntrack operations or test traffic. Approval covers only the named operations and scope. Never infer permission from a task's general goal.

Before an approved installation, activation or reboot, analyze offline recovery for enabled-intent startup, partial initialization, API/SSH/LuCI access and shutdown. This analysis is not authorization.

Network tests MUST use only Samsung SM-A500F. Before each test scenario, enumerate all Device Manager records including offline/stale/new records; set every other device to Always DIRECT; re-read and verify each actual state; record redacted results without MACs or household identifiers. Confirm Samsung is the only traffic source. Abort if any device is missing, unknown, contradictory or cannot be confirmed. Other devices are passive-check only. Earlier preflight does not authorize later scenarios.

## 7. Test Build and package lifecycle

- APK/IPK packaging is for official releases only. Test Builds are non-APK artifacts and must never be packaged, named, documented, distributed or treated as release APKs.
- tools/test-install.sh and tools/test-remove.sh are the designated Test Build install/remove entry points. Do not bypass them with manual package commands or ad hoc cleanup.
- The role/status of tools/build-test.sh must follow the current approved workflow and owner decisions. Do not assume it is obsolete, delete it or redesign it without approval. Resolve any artifact-layout dependency as part of an explicitly approved complete workflow.
- Test Build autostart is disabled by default. Installation, update and reboot MUST NOT automatically start VPN Manager or activate interception.
- The Test Build installer MUST NOT create or enable an /etc/rc.d startup link. If a matching link already exists, refuse; never adopt or delete it. Service start requires an explicit test action. Preserve native OpenWrt init/procd lifecycle.
- Official APK lifecycle hooks remain unchanged unless explicitly approved.
- Ordinary removal preserves user data and settings. Full removal is allowed only with --all --confirm-delete-data; it removes all VPN Manager data, including imported subscriptions, server configurations and settings. Never infer consent to full removal.
- Cleanup must be limited to resources demonstrably owned by VPN Manager. Never follow symlinks or delete foreign/shared resources. If ownership/state is ambiguous, refuse without destructive mutation and preserve recovery information.
- Prefer fixed, narrowly scoped ownership checks over generic filesystem scanners or custom cleanup frameworks. Every additional cleanup guard must address a concrete demonstrated risk; do not preserve overgrown cleanup architecture by adding layers.
- Test Build install/remove must be ownership-aware, idempotent, failure-safe and recoverable. Verify partial-failure behavior and preserve recovery information. Do not claim target behavior from host tests.

## 8. Git and repository workflow

Repository: vvidomina/vpn-manager-openwrt. Use only main and work.

- main contains owner-accepted changes; work is the active task branch. No task-per-branch.
- Before Git operations inspect branch, HEAD, status, diff and untracked files. Preserve unrelated and untracked work.
- Never reset, rebase, amend, force-push, overwrite, discard or delete without explicit authorization.
- Push to work only when the task explicitly authorizes it; use normal fast-forward push only.
- Merge to main only after independent review and explicit owner acceptance. A passing build/audit does not authorize merge.
- Do not delete/recreate work or worktrees or perform destructive cleanup without separate owner approval.
- Check candidate content and staged diff for secrets before commit/push.

## 9. Subagents

Subagents are read-only by default. The main agent owns task interpretation, decisions, implementation, integration and final verification.

Delegate only narrow, independent inspection/review work when the benefit exceeds coordination cost. Subagents MUST NOT edit shared files, change branches or repository state, commit/push/merge, operate the router, generate test traffic or broaden scope. Treat their findings as leads and independently verify material claims.

## 10. Task execution, audit and reporting

A task defines one coherent outcome, affected workflow, necessary scope, exclusions, permissions, minimum sufficient verification, evidence and stop conditions. Keep required implementation, integration, tests and directly affected documentation in one task. Do not create artificial stages or automatic follow-up tasks.

Stop and report if scope/architecture/permissions must change, complexity becomes disproportionate, cleanup ownership is unclear, unrelated user work may be affected, a router operation is needed but unauthorized, a secret is found, or a required tool cannot respect the WSL2 workspace.

An independent audit is read-only. Inspect the approved task, actual diff, relevant source and evidence; do not trust implementer reports as proof. Classify findings:
- Critical: safety, security, data loss or management-plane threat.
- Major: significant functional, reliability or compatibility defect.
- Minor: limited impact.

Do not invent findings or reopen closed issues without new evidence. If implementation is overcomplicated, assess simplification of design/ownership before recommending corrective layers.

Report briefly: actual changes, verified evidence and environment, unverified items, material findings, current status and the smallest owner decision needed. Host tests/builds do not prove hardware behavior. Only the owner accepts tasks and phases.
