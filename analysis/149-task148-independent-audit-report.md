# Task No. 149 — Task 148 Independent Audit Report

**Date:** 17.12.2026. **Branch:** `work`. **Audited task:** Task 148, real
domain-based routing verification on AX3000T. **Base HEAD:**
`a864e7c3a8875d4fb8824319df4485bfa8442e2f`. **Main:** unchanged
(`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No code changes were in scope.

## 1. Audit scope and method

Independent review of the Task 148 evidence against the task acceptance
criteria and the approved M-10 semantics:

- Baseline and restoration evidence: Git status, `/etc/vpnmanager` SHA-256
  before and after, `/etc/config` hashes, router processes, listeners, `nft`
  and `ip rule`, WAN/DNS checks and temporary path cleanup.
- New-server identification: subscription import log, `servers.json` fields,
  DNS for both server hosts, HTTPS reachability and actual VLESS REALITY
  tunnel use through `srv_3f780010a56f` without inventing parameters.
- Generated rules: sanitized `exact-generated.json` and
  `suffix-generated.json` showed `full:cloudflare.com` and
  `domain:cloudflare.com` respectively, only the selected server outbound,
  explicit DIRECT catch-all from `global_proxy: false`, and no
  `keyword`/`regexp`.
- Test-copy integrity: only one loopback `test-socks` inbound and the balancer
  `fallbackTag` change `direct` -> `blackhole`; both copies passed pinned
  `xray run -test`; harness used the existing `ProcessManager` test tool and
  was stopped gracefully.
- Per-case traffic proof: DNS resolution recorded; fresh curl process per
  case; trace `h=` confirmed the requested destination; external egress
  (`ip=`, `loc=`, `colo=`) independently distinguished VPN
  (`45.136.116.241`, `LT`, `VNO`) from DIRECT (`178.66.70.101`, `RU`);
  Xray access-log lines named the selected outbound tag or `direct`.
- Negative and failure cases: subdomains did not match the exact rule; the
  lookalike `notcloudflare.com` matched neither profile; a missing destination
  failed without killing Xray or destabilizing the router; a valid recovery
  request succeeded and WAN/DNS still worked.
- Documentation consistency: Task 148 report, scenario 160, matrix rows,
  roadmap and overview updates.

The audit used the recorded command outputs, sanitized artifacts and repository
diff. It did not repeat router operations.

## 2. Findings

No Critical, Major or Minor product defect was found.

### A-148-O1 — Informational, accepted: production inbound seam absent

The production compiler emits `inbounds: []` by design; no transparent proxy
exists in Phase 4. The test therefore used the Task 119 precedent: a test-only
loopback SOCKS inbound in a copy of the generated config plus a `blackhole`
balancer fallback. This is an accepted scope boundary and is not a Task 148
defect; it verifies domain matching and outbound selection, not the future
Phase 6 transparent-policy path.

### A-148-O2 — Minor observation, accepted: public test endpoints

The test used public Cloudflare endpoints (`cloudflare.com`,
`www.cloudflare.com`, `blog.cloudflare.com`) and the public lookalike
`notcloudflare.com`, not owner-controlled test domains. All resolved through
router DNS and returned the `/cdn-cgi/trace` endpoint during the run. The
evidence is reproducible while those endpoints remain available. Disposition:
accepted for this verification; a future regression run can reuse these names
or substitute owner-controlled endpoints without changing the semantics.

### A-148-O3 — Informational, accepted: runtime logs changed

Xray `access.log` grew from 0 to 1,194 bytes with the 10 test decisions, and
`error.log` grew from 128 to 384 bytes with start warnings. Persistent
`/etc/vpnmanager` files were restored byte-for-byte, and no secrets appear in
the logs. Disposition: logs retained as sanitized diagnostics; no action.

## 3. Verification of acceptance criteria

| Criterion | Audit conclusion |
|---|---|
| Exact `domain` semantics demonstrated with actual traffic | **PASS** — apex `cloudflare.com` used `srv-srv-3f780010a56f` (`45.136.116.241`, `LT`); subdomains and lookalike used DIRECT (`178.66.70.101`, `RU`). |
| `suffix` semantics demonstrated with actual traffic | **PASS** — apex and two subdomains (`www`, `blog`) used `srv-srv-3f780010a56f`; lookalike used DIRECT. |
| Domain-boundary negatives demonstrated | **PASS** — `notcloudflare.com` did not match either rule and reached DIRECT. |
| VPN and DIRECT egress independently distinguishable | **PASS** — external trace IP/country and Xray access-log tags agree for every case. |
| Unrelated devices/home traffic unaffected | **PASS within scope** — no firewall, network, wireless, DHCP, DNS or crontab changes; no global proxy; router-local loopback test only; direct WAN/DNS verified after tests. |
| Router and VPN Manager baseline restored | **PASS** — all five `/etc/vpnmanager` file hashes match baseline, `assignments.json` absent, Xray/harness stopped, `vpnmand` PID 8766 unchanged, status `DISABLED_BY_USER`, no temp paths/listeners, no reboot. |
| No Critical/Major defects remain | **PASS** — none found. |
| Minor findings documented with disposition | **PASS** — A-148-O1/O2/O3 recorded above. |
| Results reproducible and evidence-backed | **PASS** — exact profiles/rules, domains, test-copy changes, commands/decisions and sanitized diagnostics are recorded in `analysis/148`. |

## 4. Audit decision

**ACCEPT Task 148.** The approved M-10 `domain` and `suffix` semantics and
domain-boundary behavior are target-verified on AX3000T by actual traffic, with
independent egress evidence, clear Xray decisions, failure tolerance and exact
restoration of the baseline. No code fix is required. Phase 4 remains not
accepted for release, and `main` remains unchanged pending the owner's
acceptance.
