# AGENTS.md — VPN Manager for OpenWrt

## 1. Authority and status

Authority: latest explicit owner decisions/permissions → current normative documents and decision register → ROADMAP.md (phase order/scope/status) → verified source/tests/builds → agent reports (claims, not proof). Read only relevant documents. Never guess missing decisions, revive superseded requirements or reuse retired IDs. Historical reports are evidence/context, not current authority.

The owner alone accepts tasks and phases. Distinguish proposed, approved, implemented, host-tested, built, independently audited, hardware-tested and owner-accepted. One status never implies another. Phase 6 remains NOT ACCEPTED until explicit owner acceptance.

AGENTS.md defines workflow, not product requirements. It does not override normative documents. It is owner-controlled: agents/subagents/automation MUST NOT create, edit, reformat or reorganize it without explicit owner approval for that change. If an edit seems necessary, stop and propose the smallest change.

## 2. Engineering principles

Prefer the simplest sufficient OpenWrt/Linux-native solution and existing project components. Before adding custom code, managers, daemons, parsers, supervisors, timers or abstractions, identify the concrete requirement/gap and explain why an existing mechanism is insufficient. Justify code, dependency, resource, recovery and maintenance costs; otherwise omit it.

Work on the smallest complete affected workflow, including required integration, ownership, cleanup and recovery. Exclude unrelated redesign, speculative edge cases, broad environment surveys and duplicate test infrastructure. Use minimum sufficient risk-based tests; each must cover a distinct realistic risk or material gap. Test count/coverage alone do not prove quality. Reuse valid evidence when code/environment are unchanged.

If implementation grows materially beyond the apparent problem, stop and reassess. Prefer simplifying design/ownership over adding guards, layers, tests or corrective cycles to preserve unnecessary complexity. Research only concrete correctness, compatibility or safety blockers.

## 3. WSL2 workspace

Persistent WSL2 work (repositories, source, scripts, build outputs, caches and task artifacts) MUST stay under /home/user/work. Disposable test data, logs and intermediate files MUST stay under /tmp, preferably task-specific subdirectories.

Do not create working files, clones, archives, logs, caches or build directories directly under /home/user or elsewhere. Do not use home as fallback. Configure tool output/cache/temp paths where supported. Preserve existing files; never broadly clean unrelated content. OS/package-manager-managed system files are excluded. If a tool cannot comply, stop and report.

## 4. Product and security boundaries

- Target: Xiaomi AX3000T, owner-approved OpenWrt. Use the approved upstream XTLS/Xray-core main/distro/all source and pinned version (currently v26.11.9); no fork, patch or reduced build.
- Approved protocols only: VLESS+REALITY, VMess, Trojan, Hysteria2. Parse Xray JSON into typed models; never execute/pass through unvalidated raw config. Preserve native server selection and approved domainStrategy values.
- Lifecycle: procd → vpnmand → Xray Manager → launcher → xray. procd owns vpnmand only. One managed Xray. Never adopt/kill foreign or orphan processes; preserve approved singleton/lock ownership.
- Policy Manager solely owns nftables, fwmark, ip rules/routes and interception. Xray Manager owns Xray lifecycle/readiness/listeners. DNS Manager owns DNS behavior. Standard OpenWrt DNS remains until DNS Manager is approved and implemented (Phase 7).
- TPROXY readiness follows the approved contract: current Xray TCP+UDP sockets, active config, IP_TRANSPARENT=1 on both; fixed port 18081. Exclude router-originated and LAN-to-LAN traffic. Preserve SSH/LuCI/ubus management access.
- Unexpected Xray failure MUST NOT silently send PROXY traffic DIRECT. Preserve approved direct_on_failure semantics: false blocks VPN traffic; true permits only explicitly configured/observable DIRECT fallback. Policy/transaction failure must not create implicit DIRECT bypass; preserve approved safe/degraded behavior.
- No replacement VPN engine, custom health controller, unapproved router-global DNS behavior or automatic Xray restart/recovery prohibited by current decisions.
- Flow Offload D-54: owner disables software+hardware offload. App warns/refuses Apply if enabled/unknown; never changes UCI to disable it.
- IPv6 remains out of scope unless explicitly approved. No IPv6 policy/interception/tests. No DNS filtering, FakeIP, blocklists, IPv6 Guard, Quick Block, custom failover or other v1 exclusions without owner approval.
- Respect approved storage/geodata/API contracts. No /etc/config/vpnmanager; /var is non-persistent. Authorization follows rpcd SID-only model; UID/GID, peer credentials or unapproved ACL/request attributes grant no authority. gRPC is loopback-only.

## 5. Secrets

Never expose VPS IPs, UUIDs, subscription URLs, keys, passwords or other secrets in source, tests, fixtures, docs, reports, logs, screenshots, artifacts, output, commits or branches. Use exactly [VPS_IP_REDACTED] where redaction is required. Scan candidate changes and staged diff before commit. If a secret is found, stop before commit/push and report only file/location, never the value. Never rewrite history/force-push to remove old occurrences without separate approval.

## 6. Router and network safety

Read-only router inspection is allowed only if it cannot change state, interrupt services, affect traffic or expose sensitive data.

Explicit owner approval is required before install/remove/update, activation, service restart, reboot, configuration/UCI/firewall/routing/DNS/conntrack changes or test traffic. Approval covers only named operations/scope.

Before an approved installation, activation or reboot, analyze offline recovery for enabled-intent startup, partial initialization, API/SSH/LuCI access and shutdown. Analysis is not authorization.

Network tests MUST use only Samsung SM-A500F. Before EACH scenario enumerate all Device Manager records including offline/stale/new; set every other device Always DIRECT; re-read and verify actual states; record redacted results without MACs/household identifiers. Confirm Samsung is the only traffic source. Abort if any device is missing, unknown, contradictory or unverifiable. Other devices are passive-check only; prior preflight does not cover later scenarios.

## 7. Test Build and package lifecycle

- APK/IPK packaging is for official releases only. Test Builds are non-APK artifacts; never package, name, document, distribute or treat them as release APKs.
- tools/test-install.sh and tools/test-remove.sh are designated Test Build install/remove entry points. Never bypass them with manual package commands or ad hoc cleanup.
- Follow the currently approved artifact-preparation workflow. Do not assume tools/build-test.sh is obsolete, delete it or redesign it without approval.
- Test Build autostart is disabled by default. Install, update and reboot MUST NOT start VPN Manager or interception automatically. Installer MUST NOT create/enable an /etc/rc.d link. If a matching link exists, refuse; never adopt/delete it. Start only by explicit test action. Preserve native OpenWrt init/procd lifecycle; official APK hooks remain unchanged unless approved.
- Ordinary removal preserves user data/settings. Full removal requires --all --confirm-delete-data and removes ALL VPN Manager data, including imported subscriptions, server configurations and settings.
- Cleanup only resources demonstrably owned by VPN Manager. Never follow symlinks or delete foreign/shared resources. If ownership/state is ambiguous, refuse without destructive mutation and preserve recovery information. Prefer narrow ownership checks; every extra guard must address a concrete risk. Avoid generic scanners/frameworks and mount/filesystem discovery without demonstrated need.
- Test install/remove must be ownership-aware, idempotent, failure-safe and recoverable. Host tests do not prove target behavior.

## 8. Git

Repository: vvidomina/vpn-manager-openwrt. Use only main and work. main is owner-accepted; work is active task branch.

Before Git operations inspect branch, HEAD, status, diff and untracked files. Preserve unrelated work. Never reset, rebase, amend, force-push, overwrite, discard or delete without explicit authorization. Push to work only when task authorizes it; normal fast-forward only. Merge to main only after independent review AND explicit owner acceptance. Audit/build success does not authorize merge. No task-per-branch.

## 9. Subagents

Subagents are read-only by default. Main agent owns scope, decisions, implementation, integration and verification. Delegate only narrow independent inspection when worthwhile. Subagents MUST NOT edit shared files, change Git state, commit/push/merge, operate router, generate traffic or broaden scope. Treat findings as leads; independently verify material claims.

## 10. Tasks, audit and reporting

A task defines one coherent outcome, affected workflow, scope/exclusions, permissions, minimum sufficient verification, evidence and stop conditions. Keep required implementation, integration, tests and directly affected docs together. No artificial stages or automatic follow-up tasks.

Stop if scope/architecture/permissions must change, complexity is disproportionate, cleanup ownership is unclear, unrelated work may be affected, router action is needed but unauthorized, a secret is found, or WSL2 workspace rules cannot be met.

Independent audit is read-only: inspect approved task, actual diff, relevant source and evidence; do not trust implementer report. Classify findings: Critical (safety/security/data loss/management-plane threat), Major (significant functional/reliability/compatibility defect), Minor (limited impact). Do not invent findings or reopen closed issues without new evidence. If overcomplicated, assess design/ownership simplification before recommending more code.

Report actual changes, verified evidence/environment, unverified items, material findings, remaining risks and current status. Host tests/builds do not prove hardware behavior. Only the owner accepts tasks and phases.
