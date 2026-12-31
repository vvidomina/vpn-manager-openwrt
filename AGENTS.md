# AGENTS.md — VPN Manager for OpenWrt

## 1. Authority, source of truth and owner control

Follow this authority order:
1. Latest explicit owner decisions and permissions.
2. Current normative project documents and applicable specifications.
3. ROADMAP.md for phase order, task scope and current status.
4. Verified source, tests, builds and reproducible evidence.
5. Agent reports, treated as claims until independently checked.

Read the documents relevant to the task; do not scan the whole repository without a reason. Retrieve prior decisions when they materially affect the task. Never guess missing history, silently revive superseded decisions, reuse retired IDs or treat a historical report as current authority. When sources conflict, identify the conflict and stop rather than inventing a resolution.

The owner alone accepts tasks and phases. Keep statuses distinct: proposed, approved, implemented, host-tested, built, independently audited, hardware-tested and owner-accepted. None implies another. Phase 6 remains NOT ACCEPTED until the owner explicitly accepts it.

AGENTS.md is owner-controlled. Agents, subagents and automation MUST NOT create, edit, reformat or reorganize it without explicit owner approval for that specific change. If an edit seems necessary, stop, explain why and propose the smallest change. This file defines agent workflow and restrictions; it does not replace or silently amend product specifications.

## 2. Engineering principles

Prefer the simplest sufficient platform-native solution. Check OpenWrt/Linux mechanisms and existing project components before adding custom code, managers, daemons, parsers, supervisors, timers, frameworks or abstractions.

Every added mechanism must address a concrete requirement or demonstrated failure. Explain why an existing simpler mechanism is insufficient and justify code size, dependencies, resource use, failure modes, recovery and maintenance costs. If the justification is weak, omit it.

Define work as the smallest complete affected workflow, including necessary integration, ownership, cleanup and recovery. Do not expand into unrelated redesign, speculative edge cases, broad environment surveys or duplicate test infrastructure.

Preserve the original approved product requirement and observable behavior, not merely the wording of an implementation task or the constraints of the available test setup. Define material semantics before implementation, including relevant states, timing, effects on existing connections/resources, transitions, failure behavior and success conditions. Do not silently weaken, defer, remove or reinterpret requirements. Technical difficulty, cost, platform limitations or test convenience do not authorize a behavior change; surface the conflict and request the owner's decision.

Use minimum sufficient risk-based tests. Each test must cover a distinct realistic risk or material gap. Test count and coverage alone do not prove quality. Reuse valid evidence when code and environment are unchanged; do not repeat checks without new technical grounds.

Before substantial research or repeated experiments, define the question, the decision it affects, minimum sufficient evidence and a stopping condition. Stop when evidence is sufficient to make the decision. If the question cannot be resolved proportionately, report established facts, unknowns, alternatives and consequences instead of expanding research or creating another work cycle.

If implementation grows materially beyond the apparent problem, or successive fixes introduce new mechanisms to address problems created by the current approach, stop and reassess the approach itself, including requirements, semantics, ownership and supported states. Prefer narrowing the operation or replacing/simplifying the design over adding more guards, layers, states, parsers, tests or corrective tasks. Research only to resolve a concrete blocker to correctness, compatibility or safety.

## 3. WSL2 workspace and temporary files

Use WSL2 only when the task actually requires a WSL/Linux environment, such as Linux-specific builds, tests or tooling. Do not move all task work into WSL2 by default. Choose the environment and tools appropriate to the task; use available GitHub/repository tools or the existing host environment when they are sufficient. Avoid unnecessary environment switching or copying project files into WSL2.

When WSL2 is used, the only persistent project working directory is /home/user/work. The only permitted location for disposable temporary files, logs and intermediate artifacts created in WSL2 is /tmp.

Keep WSL2 repositories, source edits, scripts, build outputs, caches and persistent task artifacts under /home/user/work. Put disposable test data, logs and temporary outputs under /tmp, preferably in a task-specific subdirectory.

Do not create WSL2 project files, clones, archives, logs, caches, build directories or other working artifacts directly under /home/user or elsewhere in the WSL filesystem. Do not use the home directory as a fallback workspace. Configure WSL2 tool output, cache and temporary paths accordingly where supported. Preserve existing files; never clean unrelated content or perform broad cleanup. OS/package-manager-managed system files are excluded from this project-work restriction. If a required WSL2 tool cannot respect these locations, stop and report rather than silently writing elsewhere. These path restrictions apply to work performed in WSL2; they do not require using WSL2 and do not govern work performed in another approved environment.

At the beginning of every task, establish the actual current workspace before running task-specific commands or making changes. Check the current working directory, repository root, Git branch, HEAD commit and applicable AGENTS.md version. Treat the workspace in which the task was started as the default workspace.

Do not assume that a workspace used in a previous task is still the current workspace. Do not select or switch to WSL2 or another checkout based on previous task context, remembered paths or agent reports. Re-verify the environment for every new task.

If multiple checkouts exist or their branches/commits differ, do not switch, synchronize or select another checkout automatically. Continue only in the task's current workspace when its identity and task baseline are clear; otherwise stop and report the discrepancy to the owner.

Before invoking WSL2, identify the exact operation requiring Linux and explain why the current Windows environment or available repository tools cannot perform it. Use WSL2 only for that operation; keep ordinary task work in the original workspace.


## 4. Product architecture and security boundaries

Respect the approved component ownership:
- Policy Manager solely owns nftables, fwmark, ip rules/routes and traffic interception.
- Xray Manager owns Xray lifecycle, readiness and listeners.
- DNS Manager solely owns DNS behavior. Standard OpenWrt DNS remains in use until DNS Manager is approved and implemented (Phase 7).

Use the approved upstream XTLS/Xray-core source and pinned version (currently v26.11.9), with the approved full build variant. Do not use a fork, patch, reduced/Minimal build or replacement VPN engine. Preserve approved protocols only: VLESS+REALITY, VMess, Trojan and Hysteria2. Use Xray's native server selection; do not implement a custom health controller or server-selection algorithm.

Parse Xray JSON into typed, validated models. Never execute, trust or pass through unvalidated raw configuration. Preserve approved domainStrategy values AsIs, IPIfNonMatch and IPOnDemand.

Preserve the approved lifecycle:
procd → vpnmand → Xray Manager → launcher → xray.
procd owns vpnmand only. Keep one managed Xray process. Never adopt, stop or kill foreign/orphan processes. Preserve the approved singleton and lock ownership model. Do not add automatic Xray restart/recovery behavior unless a current owner-approved decision explicitly requires it.

TPROXY readiness must follow the approved contract: verify the current Xray process sockets for TCP and UDP, the active configuration and IP_TRANSPARENT=1 on both sockets. The listener port is fixed at 18081. Capture must exclude router-originated traffic and LAN-to-LAN traffic. Preserve SSH, LuCI, ubus and other approved management-plane access.

Unexpected Xray failure MUST NOT silently send PROXY traffic DIRECT. Preserve the approved direct_on_failure semantics: false blocks VPN traffic; true permits only the explicitly configured and observable DIRECT fallback. There is no implicit DIRECT fallback. Policy or transaction failure must not create an implicit DIRECT bypass; preserve the last safe policy or the explicitly approved safe/degraded behavior.

Do not add unapproved router-global DNS behavior. DNS Manager is Phase 7; router-global DNS interception/policy is outside Phase 6 unless a current owner-approved decision changes that boundary. Standard OpenWrt DNS remains in use until DNS Manager is implemented and approved.

IPv6 remains out of scope unless explicitly approved. Do not add IPv6 policy, interception or tests. Do not change flow-offload configuration on the owner's behalf. Under D-54, software and hardware flow offload must be disabled by the owner; the app warns and refuses Apply if either is enabled or its state is unknown, and does not change UCI to disable it.

Respect approved storage, geodata and API contracts. Do not introduce /etc/config/vpnmanager; /var is non-persistent. Do not add DNS filtering, FakeIP, blocklists, IPv6 Guard, Quick Block, custom failover or other v1 exclusions without owner approval. Authorization follows the approved rpcd SID-only model; UID/GID, peer credentials or unapproved ACL/request attributes do not grant authority. gRPC remains loopback-only.

## 5. Secrets and infrastructure data

Never expose VPS IP addresses, UUIDs, subscription URLs, keys, passwords or other secrets in source, tests, fixtures, documentation, reports, logs, screenshots, artifacts, output, commits or branches.

Use exactly [VPS_IP_REDACTED] where redaction is required. Inspect candidate changed/untracked files before staging and inspect staged diffs before commit. If a secret is found, stop before commit/push and report only the file and location, never the secret value. Never rewrite history or force-push to remove prior occurrences without separate explicit owner authorization.

## 6. Router and network safety

Target hardware: Xiaomi AX3000T with the owner-approved OpenWrt version.

Read-only router inspection is allowed only if it cannot change state, interrupt services, affect traffic or expose sensitive data.

Explicit owner approval is required before installation, removal, update, activation, service restart, reboot, configuration/UCI changes, firewall/routing/DNS/conntrack changes or test traffic. Approval covers only the named operations and scope. A general task approval does not authorize router-side actions unless they are explicitly listed.

Before an approved installation, activation or reboot, analyze offline recovery for enabled-intent startup, partial initialization, API/SSH/LuCI access and shutdown. This analysis is not authorization to perform the operation.

Network tests MUST use only Samsung SM-A500F. Before EACH test scenario:
1. Enumerate all Device Manager records, including offline, stale and newly discovered records.
2. Set every device except Samsung SM-A500F to Always DIRECT.
3. Re-read and verify each device's actual state.
4. Record redacted results without MAC addresses or household identifiers.
5. Confirm Samsung is the only traffic source for the scenario.

Abort if any device is missing, unknown, contradictory or cannot be confirmed. Other devices are passive-check only. A preflight for one scenario does not authorize a later scenario.

## 7. Test Build and package lifecycle

APK/IPK packaging is for official releases only. Test Builds are non-APK artifacts and must never be packaged, named, documented, distributed or treated as release APKs.

tools/test-install.sh and tools/test-remove.sh are the designated Test Build installation/removal entry points. Do not bypass them with manual package commands or ad hoc cleanup.

Follow the currently approved artifact-preparation workflow. Do not assume tools/build-test.sh is obsolete, delete it, deprecate it or redesign it without explicit owner approval. Resolve any artifact-layout dependency only as part of an explicitly approved complete workflow.

Test Build autostart MUST be disabled by default. Installation, update and reboot MUST NOT automatically start VPN Manager or activate interception. The Test Build installer MUST NOT create or enable an /etc/rc.d startup link. If a matching link already exists, refuse; never adopt or delete it. Service start requires an explicit test action. Preserve native OpenWrt init/procd lifecycle. Official APK lifecycle hooks remain unchanged unless explicitly approved.

Ordinary removal MUST preserve user data and settings. Full removal is allowed only with --all --confirm-delete-data; it removes ALL VPN Manager data, including imported subscriptions, server configurations and settings. Never infer consent to full removal.

Cleanup must be limited to resources demonstrably owned by VPN Manager. Never follow symlinks or delete foreign/shared resources. If ownership or state is ambiguous, refuse without destructive mutation and preserve recovery information. Fail-closed means refusing the operation when ownership or state is ambiguous; it does not require classifying or recovering every possible filesystem state. Inspect only the narrowly defined resources required by the supported operation. Prefer fixed, narrowly scoped ownership checks over generic filesystem scanners or custom cleanup frameworks. Do not add broad mount/filesystem discovery unless a concrete requirement proves it necessary.

Test install/remove must be ownership-aware, idempotent, failure-safe and recoverable within the supported workflow. Verify relevant partial-failure behavior and preserve recovery information. Do not build generalized recovery for arbitrary filesystem states. Host tests do not prove target behavior.

When host verification is sufficient to proceed to target-hardware verification, stop expanding host-side lifecycle or test infrastructure and assess the smallest safe end-to-end deployment using the existing approved workflow. Inspect the actual installed version, installation/resource ownership, data-preservation requirements, designated scripts and recovery path. Change scripts only to fix a demonstrated blocker to that transition. Prepare the exact operation sequence, partial-failure behavior, management safeguards and post-install checks. Obtain explicit owner permission before each router state-changing operation. Report installation, readiness, management access, traffic behavior, failure handling and phase acceptance separately.

## 8. Git and repository workflow

Repository: vvidomina/vpn-manager-openwrt. Use only main and work. Do not create task-per-branch branches.

Before Git operations inspect the current branch, HEAD, status, diff and untracked files. Preserve unrelated and untracked work.

Never reset, rebase, amend, force-push, overwrite, discard or delete without explicit owner authorization. Push completed task changes to work by default using a normal fast-forward push; a separate per-task push authorization is not required. This does not authorize changes to or pushes to main. Merge to main only after independent review AND explicit owner acceptance. A passing build or audit does not authorize merge. Do not delete/recreate work or worktrees or perform destructive cleanup without separate approval.

Inspect candidate content and staged diff for secrets before commit/push.

## 9. Subagent delegation

Subagents are read-only by default. The main agent owns task interpretation, scope, decisions, implementation, integration and final verification.

Delegate only narrow, independent inspection/review work when the benefit exceeds coordination cost. Subagents MUST NOT edit shared files, change branches or repository state, commit/push/merge, operate the router, generate test traffic or broaden scope. Avoid delegation for work that is not meaningfully parallel. Treat subagent findings as leads and independently verify material claims.

## 10. Task execution, independent audit and reporting

A task defines one coherent outcome, affected workflow, necessary scope, exclusions, permissions, minimum sufficient verification, completion evidence and stop conditions. Keep required implementation, integration, tests and directly affected documentation in one task. Do not create artificial stages or automatic follow-up tasks.

Any requirement deferred or excluded from the current implementation must remain traceable to its original requirement and owner decision, with its rationale, user impact, unresolved issues and status. A deferral is not implementation or resolution.

Stop and report before proceeding if scope, architecture or permissions must change; complexity becomes disproportionate; cleanup ownership is unclear; unrelated user work may be affected; a router operation is needed but unauthorized; a secret is found; or a required tool cannot respect the WSL2 workspace.

An independent audit is read-only. Inspect the approved task, actual diff, relevant source and evidence; do not trust implementer reports as proof. Classify findings:
- Critical: safety, security, data loss or management-plane threat.
- Major: significant functional, reliability or compatibility defect.
- Minor: limited impact.

Do not invent findings or reopen closed issues without new evidence. If implementation is overcomplicated, assess whether simplifying design or ownership is the correct remedy before recommending more code.

Final reports state actual changes, verified evidence and environment, unverified behavior/skipped checks, material findings, remaining risks and current status. Host tests/builds do not prove target-hardware behavior. Only the owner accepts tasks and phases.
