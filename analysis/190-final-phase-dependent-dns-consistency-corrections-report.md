# Task 190 — Final Phase-Dependent DNS Consistency Corrections

Date: 2026-12-21
Branch: `work`
Baseline before edits: `50fbdf833d02710259bb02da01dfeb263e7255d0`

## 1. Summary

Corrected the three remaining phase-dependent DNS inconsistencies found after Task 189. The changes are documentation-only.

- Updated the Always DIRECT UI explanation in the Device Manager contract.
- Updated the device state model so it no longer claims that all devices permanently use one standard router DNS path.
- Updated the architecture error and recovery matrix so DNS failure and `dnsmasq` recovery are phase-dependent.

No product code, package, router, UCI, DNS, firewall or network state was changed.

## 2. Changed files

- `analysis/11-stage2-component-contracts.md`
- `analysis/20-state-machines.md`
- `analysis/10-stage2-architecture.md`
- `analysis/190-final-phase-dependent-dns-consistency-corrections-report.md`

## 3. Corrections applied

### C-01. Device Manager Always DIRECT explanation

Section 13.1 now states that Always DIRECT uses standard OpenWrt DNS behavior before Phase 7 and the approved DIRECT/local DNS path after Phase 7. It does not imply DNS filtering, traffic blocking or per-device DNS attribution.

### C-02. Device state model and DNS attribution

Section 6.2, rule 4, now states that Device Manager does not implement DNS attribution as a separate capability. Before Phase 7, devices use standard OpenWrt DNS behavior. After Phase 7, DNS path selection is governed by DNS Manager and the effective routing/DNS policy.

### C-03. Architecture error and recovery matrix

Section 10 entries for `DNS does not answer` and `dnsmasq crashed` now distinguish pre-Phase 7 and post-Phase 7 behavior. Before Phase 7, standard OpenWrt DNS remains outside VPN Manager's DNS management. After Phase 7, DNS failures and recovery belong to DNS Manager within its ownership boundary, using the Policy Manager interface for any required network-policy change.

No DNS retry threshold, timer, fallback behavior, DNS state or API method was invented. DQ-04 remains open.

## 4. Repository-wide search

Searched active normative documentation for outdated claims that:

1. Always DIRECT permanently uses standard OpenWrt DNS.
2. All devices permanently use one standard router DNS path.
3. DNS failures are permanently outside VPN Manager's responsibility.
4. `dnsmasq` recovery is permanently outside DNS Manager's responsibility.

Remaining matches are phase-dependent statements or historical records. No active normative contradiction remains in the audited DNS scope.

## 5. Verification

- `git diff --check`: passed.
- Protected untracked files remain untouched: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 6. Unchanged decisions and open questions

- D-186 remains in force.
- D-187-01 remains in force.
- DQ-04, DQ-06A and DQ-06B remain open.
- S2-08 / REQ-015 UCI read-only boundary remains unchanged.
- Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables.
- DNS Manager owns DNS policy, DNS configuration and DNS runtime only.
- Phase order remains Phase 6 → Phase 7 → Phase 8 → Phase 9 → Phase 10.

## 7. Branch and commit state

- Branch: `work`.
- Commit and push follow this report. No merge into `main`.