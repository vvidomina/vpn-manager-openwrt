# AGENTS.md — Operating Rules for VPN Manager for OpenWrt

## 1. Authority and workflow

Priority: owner decisions → current normative docs (`analysis/14`, `00-README`, `10`,`11`,`12`,`13`,`17`,`20`,`23`,`52`) → `ROADMAP.md` (phase order/scope/status) → reports (evidence only). Never reuse/delete IDs; mark replaced items `superseded`; no owner decision means an open question, never a guess. `AGENTS.md` never overrides normative docs. Phase 6 NOT ACCEPTED until owner acceptance.

Platform-native first: check exact-version official docs/source for an existing OpenWrt/Xray/project mechanism before proposing any daemon, timer, supervisor, script or abstraction; custom only for a documented gap. Read `00-README.md`, `ROADMAP.md`, `analysis/14`, task docs and Skill `.freebuff/skills/openwrt-development-workflow/SKILL.md` (report if unavailable); `.freebuff/` is ignored.

Windows/Freebuff is the workspace; Git is the only transfer to WSL2 Ubuntu 24.04 (build/verify only, no edits). Before edits inspect branch/HEAD/status/untracked; preserve unrelated work. Docs/code/logs English; owner chat Russian; no Russian Go comments. Update affected docs/traceability/tests in the same task; check links, IDs, statuses, `git diff --check`.

## 2. Non-negotiable restrictions

- Full upstream Xray `XTLS/Xray-core` `main/distro/all` (D-15); only VLESS+REALITY, VMess, Trojan, Hysteria2 (D-04) with typed JSON parsing. Build `analysis/76` §13: one `vpnmanager` APK with project Xray, hard conflict `xray-core`, no auto-removal, official APK hooks unchanged.
- Lifecycle: `procd → vpnmand → Xray Manager → launcher → xray`; procd owns only `vpnmand`; one managed Xray; foreign/orphan never adopted/killed; one kernel flock singleton.
- Failure D-16/D-22/D-23/D-26: no auto Xray restart after unexpected exit; explicit recovery only; `direct_on_failure=false` blocks VPN traffic, `true` explicit observable DIRECT fallback; policy/transaction failure never falls back to DIRECT: keep last policy or `DEGRADED/POLICY_EMERGENCY`.
- Policy/routing D-39–D-56 (`analysis/18`): Flow Offload off (D-54); existing connections keep class (D-56); management plane protected (D-55). Policy Manager sole owner of nftables/fwmarks/ip rules/routing; no broad cleanup, conntrack flush/deletion, unrelated changes or IPv6 enablement.
- Geodata D-42–D-49 (RoscomVPN `.dat`, Xray native updater only); storage `analysis/13` (no `/etc/config/vpnmanager`, `/var` non-persistent); authorization `analysis/12` (rpcd SID only, loopback gRPC, no UID/peer/acl authority).
- Excluded v1: blocklists/DNS filtering/FakeIP/IPv6 Guard/Quick Block/custom failover/`analysis/22` §5 items; DNS Manager Phase 7; SSH/LuCI/ubus stay available.

**Secrets and VPS IP (permanent).** Never expose VPS IPv4/IPv6, UUIDs, subscription URLs, keys, passwords or secrets in source, tests, fixtures, docs, reports, logs, screenshots, artifacts, output, commits or branches. Use exactly `[VPS_IP_REDACTED]`. Scan candidate changed/untracked files before staging and staged diff before commit. If found, stop before commit/push; report only file and location, never the address. Never rewrite history or force-push to remove old occurrences without separate explicit owner authorization.

## 3. Authorization and router safety

Architecture approval does not authorize implementation; code changes need explicit owner authorization and task scope. Router operations need explicit authorization for exact operation/environment: never infer permission to install/remove/update, restart services, change UCI/firewall/routing/DNS, reboot, run target tests, activate interception or generate traffic. Owner controls test windows; never interrupt owner tests. Never sudo; use `request_elevation`.

**Samsung SM-A500F-only tests (permanent).** Only the designated Samsung may generate VPN test traffic. Before EVERY router network-test scenario: enumerate all Device Manager records incl. offline/stale/new; identify Samsung; set all other devices `Always DIRECT` via product API; re-read state and verify each is actually `Always DIRECT`; record redacted results (never MACs/household identifiers); confirm Samsung is the only traffic source; start only if all pass. Any non-Samsung device that cannot be set, is missing, unknown, contradictory or unverifiable (incl. offline) aborts before traffic. Earlier preflight never covers later scenarios. Primary PC and other devices never generate test traffic. Authorizes no router operation. Stop on identity mismatch, isolation failure or secret exposure.

## 4. Version control (owner requirement, permanent)

- Inspect source/package metadata, tags/releases, version history and project rules before any version change.
- Monotonic Unix-like progression; never reuse, repeat or decrease a version.
- Distinguish application version from package release/revision (`PKG_VERSION` vs `PKG_RELEASE`).
- Verify source metadata, package metadata and docs agree.
- Test Build IDs never become official release versions or increment official package release.
- Follow the existing scheme; no replacement without owner approval.

## 5. Test installation and removal (owner requirement, permanent)

- Test Build install/update/remove use only audited `tools/` scripts.
- Audit full payload and side effects before use/change: owned/generated files, dirs, persistent/runtime state, processes, services, procd/init, cron, locks, firewall includes, nftables, marks, `ip rule`, routes, temp artifacts.
- Install/remove must be ownership-aware, idempotent, failure-safe and recoverable; never delete shared/foreign resources.
- Never bypass incomplete/unsafe scripts with manual package commands or ad hoc cleanup.
- An `/etc/rc.d` symlink is not owned merely because it targets `/etc/init.d/vpnmanager`.

## 6. APK and Test Build separation (owner requirement, permanent)

APK is built only for an official release. A Test Build is not an APK; never package, name, document or treat it as a release APK. Test Build generation/installation uses only the non-APK path (`tools/build-test.sh`); never run SDK APK packaging for a Test Build.

## 7. Test Build autostart (owner requirement, permanent)

Autostart is disabled by default for every Test Build. Install, update and router reboot must not start VPN Manager or activate interception automatically. The installer must not create/enable an `/etc/rc.d` autostart link; a pre-existing matching link is refused, never adopted or deleted. Service starts only by explicit test action. Verify at init/procd/package lifecycle level. Official APK `postinst` is unchanged.

## 8. Git workflow and reporting

`main` = accepted only; `work` = active task branch. Preflight: `work` exists, clean except known preserved files, no unexpected commits/divergence, syncable with `origin/main`; else stop. Never reset/overwrite/force-update/delete; preserve rejected work and untracked files. Commit task files only; VPS/secret scan before staging and commit; normal fast-forward `git push origin work` only; never force-push. Merge to `main` only after successful audit and explicit owner acceptance (`--no-ff`, push, verify remote). Deleting/recreating `work`/worktrees or destructive cleanup needs separate owner approval.
Subagents: read-only only; main agent owns scope, decisions, implementation, verification and checks. Report only verified facts; separate host/build/race from target evidence; never claim PASS without execution/verification, target compatibility from host/build tests, or Phase 6 acceptance from a report.

Stop and report if: unexpected/unrelated changes; ambiguous remote baseline; VPS/secret in candidate content; unsafe ownership/cleanup; need for new lock owner/process manager/daemon/watchdog or owner-decision/architectural change; unrecoverable lifecycle state; Major finding unfixable in scope; verification needs router/target traffic; a test passes only by weakening requirement or hiding error. Report blocker and next action.
