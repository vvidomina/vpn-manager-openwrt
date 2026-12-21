# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

Operating rules only. This file does not replace normative specifications; it states where they live and how to work. Technical values live in canonical documents.

## 1. Purpose, authority and sources of truth

VPN Manager is a simple, mobile-VPN-like manager for OpenWrt. DNS management is an approved v1 component scheduled for Phase 7, after Phase 6 Routing & Policy Manager; it is not deferred or post-release. Use standard OpenWrt/Xray mechanisms before proposing new ones. No daemons/timers/health or log managers/event buses/generic abstractions without proven documented need; custom DNS daemon/DoH client/timer/dependency requires a documented platform-capability gap. No optional or "just in case" features.

Authority boundaries: (1) latest confirmed owner decisions govern approved product decisions; (2) ROADMAP governs phase order, sequencing, dependencies, status, scope; (3) analysis/14 plus current normative docs govern requirements, architecture, API/ACL, data models, behavior, security, acceptance criteria; (4) AGENTS governs workflow, authorization, repo handling, verification, reporting and is not a parallel product spec; (5) historical reports are evidence/context and do not silently override current decisions or normative docs.

ROADMAP.md does not replace normative requirements. Conflict resolution: (1) latest confirmed owner decision; (2) decision register/current normative docs after checking status; (3) requirements/architecture/API contracts after verifying currency; (4) earlier docs/reports as history only when superseded. Mark replaced decisions `superseded`. Never delete or reuse a requirement, scenario or retired ID. Document type/currency independent (`analysis/00-README.md` §3). With no owner decision, record an open question; never present a guess as approved requirement. `AGENTS.md` is not authority to rewrite normative docs outside a task.

Roadmap alignment: before each task, read relevant ROADMAP section and check current phase order/status/dependencies/scope; do not hardcode phase status. Sequence: 5 Device Manager; 6 Routing & Policy Manager and Transaction Manager; 7 DNS Manager; 8 Product UX and operational LuCI; 9 Packaging and package lifecycle; 10 Release Candidate and Xiaomi AX3000T acceptance. Rules: Phase 5 acceptance/Device Manager ownership; Phase 6 routing/Policy ownership; Phase 6 Transaction Manager and D-06; Phase 6 DNS integration contract before implementation begins; Phase 7 DNS Manager ownership; Phase 8 LuCI; Phase 9 packaging; Phase 10 target acceptance; v1 exclusions and release gates. Phase 6 dependency: before Phase 6 implementation begins, define routing/DNS integration contract sufficiently, including interface for DNS policy to request/use routing path; DNS stays Phase 7. D-06: full staged apply/trial/commit/rollback and Transaction Manager belong to Phase 6.

Platform-native mechanisms: before proposing/implementing a new daemon, manager, supervisor, timer, process lifecycle script, abstraction or dependency, check whether the target platform or an existing project component already provides a suitable mechanism. Identify it, check official docs and exact-version capabilities, identify covered and unmet requirements, use existing mechanism if sufficient, propose custom mechanism only for a documented gap. Do not start implementation while this choice is unresolved; state the specific gap if custom solution is required.

## 2. Skills and required context

Skills are part of the workflow; they do not replace these rules. For every task, determine which available Skills apply and use them. The project Skill `openwrt-development-workflow` is mandatory for development/maintenance tasks when available; it defines Windows → Git → WSL2 workflow, SDK build/verification, Git/router limits. Read it before the actions it governs. Actual location, verified by filesystem inspection: `.freebuff/skills/openwrt-development-workflow/SKILL.md`. Locate a Skill by inspecting the workspace; never assume its path. `.freebuff/` is git-ignored/untracked: do not commit/copy/relocate without owner decision. A Skill does not replace this file or normative docs or override owner instructions/approved decisions/restrictions. If a required Skill is unavailable, tell the owner before doing the work. Do not declare unrelated Skills mandatory.

Required reading: every task reads this file and `analysis/00-README.md`; relevant Roadmap section; `analysis/14` when a decision, conflict or scope boundary is relevant; only task-related normative docs; historical reports only when needed; applicable Skills. Before editing inspect root, branch, HEAD, `git status`, untracked files. Read first by task: architecture/lifecycle—`analysis/10`,`11`,`20`; traffic/Xray/DNS/UDP—`analysis/18`,`20`; API/ACL—`analysis/12`,`52`§5-6; data/storage/logs—`analysis/13`,`52`§9; requirements/scope—`analysis/17`,`22`; tests—`analysis/23`,`71`; build/packaging—`analysis/52`,`76`§13; history—only when needed. `analysis/76`: §1-12 history, §13 normative.

## 3. Language

Repo-authored docs/reports/audit/task specs/persisted artifacts must be English. Codex task instructions and acceptance criteria must be English. Owner-facing chat responses must be Russian. Existing legacy docs may remain; do not mass-translate unrelated docs. Code identifiers/comments/logs/errors/technical text must be English except approved product localization. Do not change runtime UI strings in documentation work. Go source comments must be English; Russian comments in Go files are prohibited. When modifying Go files, do not introduce Russian comments; convert touched Russian comments to English.

## 4. Security and non-negotiable restrictions

Each restriction is defined normatively in the named document; AGENTS states the operational prohibition and source, not the technical specification.

- **Xray source (D-15):** full upstream `XTLS/Xray-core` `main/distro/all` only; no fork/patch/reduced/Minimal. Refs `analysis/14` §12, `analysis/76` §13.
- **Protocols (D-04):** VLESS+REALITY, VMess, Trojan, Hysteria2 only; Xray JSON parsed into typed model only, never executed/passed through. Refs `analysis/14`, `analysis/22` §5.
- **Lifecycle/singleton:** `procd → vpnmand → Xray Manager → launcher → xray`; procd manages `vpnmand` only; one managed Xray; orphan refused. Refs `analysis/52` §7-8, `analysis/71` §4.
- **D-16:** no automatic Xray restart on unexpected child exit; `vpnmand` stays available.
- **Traffic/server selection:** Always DIRECT first; UDP defaults DIRECT; allowlisted ports tunnelled; standard Xray observatory/model. Ref `analysis/18` §3-7.
- **Storage/logs:** no `/etc/config/vpnmanager`; paths/owners/limits/migration/rotation normative. Refs `analysis/13`, `analysis/52` §9. `/var` not persistent.
- **Build:** flags/`CGO_ENABLED`/toolchain/host-cross normative; `go` directive minimum floor. Ref `analysis/76` §13.
- **Packaging:** one `vpnmanager` APK with project Xray; hard conflict external `xray-core`; never auto-remove foreign package. Refs `analysis/52` §11, `analysis/71` §8.
- **Excluded v1:** no reintroduction of `analysis/22` §5 items without owner decision.
- **Release gates:** Test Build → procd Integration Test → test operation → owner decision → RC → owner approval; never skip/infer from build. Ref `analysis/23`.
- **Authorization:** SID-only, valid rpcd SID incl. local root; UID/GID, `SO_PEERCRED`, ubus attrs, `req.acl.*` grant no authority; loopback gRPC transport only.
- **No secrets** in logs/reports/screenshots/commits/diagnostics.
- **No unauthorized access** to UCI/firewall/routing/DNS/system resources.
- **Fail-closed** behavior and predictable recovery.
- **No IPv6 policy/Guard/tests** in v1.
- **DNS Manager Phase 7 (v1):** owns DNS policy/config/runtime only; Policy Manager sole owner of nftables/fwmarks/`ip rule`/routing tables; no competing network-policy owner; no Blocklists/AdBlock/Malware/Phishing/DNS filtering/FakeIP/IPv6; separate authorized task; routing/DNS contract before Phase 6 begins.
- **No Blocklists/AdBlock/Malware/Phishing** or other v1-excluded features.

## 5. Task execution, verification and reporting

Task execution efficiency: aim to complete one Roadmap task per working day. Keep related preparation, implementation, tests, documentation and audit in one coherent task. Determine sufficient evidence scope before starting. Do not repeat completed checks without new technical grounds; reuse valid evidence when implementation/environment unchanged. Fix mandatory findings in scope. Do not expand scope for optional improvements. Activity/analysis/documentation volume alone is not completion. The daily target must never weaken security, reliability, testing or acceptance criteria.

Authorization and scope: architecture approval does not authorize implementation. Code changes require explicit owner authorization and defined task scope. Router operations require explicit authorization for exact operation/environment. A task authorizes only operations explicitly in scope. Never infer permission to install packages, change config, restart services, reboot, run target tests or alter network state. Owner controls router test windows/processes. Do not interrupt/stop/modify owner-run tests unless authorized. Do not silently change approved decisions or expand scope.

Before designing/implementing a new mechanism, complete the platform-native capability check from §1. Before editing: read this file, applicable Project Skills and relevant normative docs; inspect repo root, branch, HEAD, `git status`, untracked files.

Status vocabulary — never merge these levels: specified/approved → documented → implemented → build-verified → integration-verified → test-environment-verified → target-verified → release-verified. One status never implies the next. No document, static analysis, whitespace check or agent report raises a status.

Verification and independent audit: agent reports are evidence, not proof. Independently inspect actual changes, security implications, regressions and requirement traceability. Fix mandatory findings before requesting acceptance. Do not claim target verification from host tests or a successful build. Preserve the distinction between specified, implemented, build-verified, integration-verified, test-environment-verified, target-verified and release-verified.

## 6. Documentation governance

Documentation is part of the task, not a follow-up. Scope of change: assess affected documentation for any change to requirements, architecture, API, models, states, behaviour, security, UI, tests or build; do not finish with implemented changes while normative docs are outdated; update docs and implementation in the same task/branch unless owner separated them. Decision/requirement location order: record owner decision in `analysis/14`; reflect in profile normative document; update requirement/traceability in `analysis/17`; update architecture/API/ACL/UI/state/runtime contracts; update verifiable conditions/scenarios in `analysis/23`. Use existing documents/registers; no parallel registers/summaries/sources of truth. Consistency: find dependent documents/cross-references; search outdated wording/examples/tables/JSON/schemas/API/ACL/test scenarios; update whole chain; check decisions/requirements/architecture/implementation/tests do not contradict; keep §3 rules; mark replaced provisions `superseded`. Status/evidence: keep §5 status levels separate; no single document/static analysis/whitespace check/agent report raises status; version-dependent technical claims cite exact version and commit; reports/experiments are evidence, not requirements/decisions. Check before completion: currency, links, REQ/scenario IDs, outdated wording, approved decisions, statuses, primary source refs, `git diff --check`.

## 7. Git workflow

`main` accepted changes only; `work` only active task branch; one task at a time; no parallel task branch. Preflight `work`: exists, clean except known preserved files, no unexpected commits/divergence, can sync with latest `origin/main`. If dirty/diverged/unusable, stop and report; never reset/overwrite/discard/force-update/delete. All changes, tests, fixes, audit in `work`. PR only when required; not a completion condition. Audit independently; fix findings in `work`; wait for owner acceptance. Commit task changes to `work`; verify remote; push only normal fast-forward `git push origin work`; never force-push. Review does not authorize merge; merge requires successful audit and explicit owner acceptance of that task. Merge with `--no-ff`, push `main`, verify local `main` equals `origin/main`. Align `work` to updated `main` by fast-forward only; if unsafe/ambiguous, stop and ask owner. Deleting/recreating `work`, worktrees or destructive cleanup requires separate explicit owner authorization. Interrupted/rejected task: preserve `work`, changes and unrelated untracked files. Never force push/delete, rewrite history, bypass protection, or reset losing changes without authorization; never delete `main`, tags or commits.