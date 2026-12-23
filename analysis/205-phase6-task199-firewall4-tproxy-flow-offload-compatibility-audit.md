# Task 199 — OpenWrt Firewall4 TPROXY and Flow Offload Compatibility Audit

**Date:** 2026-12-23
**Branch:** `work` (starting HEAD `403e7f0def477985d6093dccafb8cc23ed0301bd`; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`).
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.
**Status:** Read-only audit and isolated host evidence only. No router or production network state was changed. No implementation was performed.

## 1. Exact router and host environment

### Router (read-only inspection)

- Device: Xiaomi AX3000T.
- OpenWrt: `25.12.6`, revision `r33311-981c978eff`.
- Kernel: `6.12.112`, `aarch64`, OpenWrt GCC 14.3.0.
- nftables: `v1.1.6` (`nftables-json-1.1.6-r2`).
- iproute2: `6.18.0`.
- Only nftables table present: `inet fw4`.
- `vpnmand` PID `31917` is running.
- No Xray process observed.
- No `inet vpnmanager` table, no project `ip rule`, and no routing table `1000`.
- `br-lan` is a bridge with ports `lan2`, `lan3`, `lan4`, `phy0-ap0`, `phy1-ap0`; IPv4 address `192.168.1.1/24`.
- `br_netfilter` module is absent; `/sys/module/br_netfilter` and bridge-nf sysctls are absent.
- TPROXY modules are loaded: `nft_tproxy`, `nf_tproxy_ipv4`, `nf_tproxy_ipv6`.
- `conntrack` utility is not installed.
- `ss` and `netstat` are not installed.

### Host / test environment

- Primary development workspace on Windows with Freebuff.
- WSL2 Ubuntu 24.04, kernel `6.18.58.1-microsoft-standard-WSL2`.
- Go `1.27.4`.
- Isolated tests use `unshare -rnm` network namespaces and veth pairs only. No host networking configuration was changed.

## 2. Exact installed firewall4 version and matching source revision

Installed package:

- `firewall4-2025.03.17~b6e51575-r2`
- Architecture: `aarch64_cortex-a53`
- Origin: `feeds/base/network/config/firewall4`
- License: ISC

Matching upstream source:

- OpenWrt `firewall4` project, commit `b6e5157527d361f99ad52eaa6da273cb0f2dfd59`, dated 2025-03-17.
- Source URL: `https://git.openwrt.org/project/firewall4/commit/?id=b6e5157527d361f99ad52eaa6da273cb0f2dfd59`
- Release context: OpenWrt `v25.12.6`.

Important installed files inspected:

- `/sbin/fw4`
- `/usr/share/firewall4/main.uc`
- `/usr/share/firewall4/templates/ruleset.uc`
- `/usr/share/ucode/fw4.uc`
- `/etc/config/firewall`
- `/etc/nftables.d/*`
- `/usr/share/nftables.d/*`

## 3. Source references for important claims

### Installed firewall4 extension implementation

- `/usr/share/ucode/fw4.uc`, lines 814-825: automatic include discovery for `ruleset-pre`, `ruleset-post`, `table-pre`, `table-post`, `chain-pre`, and `chain-post`.
- `/usr/share/ucode/fw4.uc`, lines 1831-1856: `includes(position, chain)` emits `include` statements at the requested position.
- `/usr/share/ucode/fw4.uc`, lines 3230-3270: UCI include parsing and validation for `position` and `chain`.
- `/usr/share/firewall4/templates/ruleset.uc`, lines 117 and 131: `chain-prepend` and `chain-append` positions in the `input` chain.
- `/usr/share/firewall4/templates/ruleset.uc`, lines 140 and 148: `chain-prepend` and `chain-append` positions in the `forward` chain.
- `/usr/share/nftables.d/README`: automatic include directory names and positions.

### Flow Offload implementation

- `/usr/share/firewall4/templates/ruleset.uc`, flowtable definition: `hook ingress priority 0`, devices, and `flags offload` when hardware offload is enabled.
- `/usr/share/firewall4/templates/ruleset.uc`, `forward` chain: `meta l4proto { tcp, udp } flow offload @ft;` (rendered as `flow add @ft`) is the first rule, followed by `chain-prepend` forward includes.
- `/usr/share/ucode/fw4.uc`, lines 540-570: `resolve_offload_devices()` and `resolve_hw_offload_devices()`.
- `/usr/share/ucode/fw4.uc`, lines 478-490: `nft_try_hw_offload()` tests whether all selected devices support hardware offload.

### Kernel and nftables references

- Linux kernel documentation, Netfilter flowtable infrastructure: flowtables are ingress-hook fast paths and flows are selected from the forward chain.
- nftables man page: flowtable entries are added by the `flow add` expression in a forward-chain rule.
- Observed router conntrack entries include `[HW_OFFLOAD]`, proving hardware offload is active for real flows.

## 4. Actual AX3000T ruleset observations

### Generated and running `inet fw4`

- The generated ruleset and running ruleset both contain only `table inet fw4`.
- `input` chain:
  - `type filter hook input priority filter; policy drop;`
  - `iif "lo" accept`
  - `ct state vmap { established : accept, related : accept }`
  - zone jumps for `br-lan` and WAN
  - `jump handle_reject`
- `forward` chain:
  - `type filter hook forward priority filter; policy drop;`
  - `meta l4proto { tcp, udp } flow add @ft`
  - `ct state vmap { established : accept, related : accept }`
  - zone jumps
  - `jump handle_reject`
- `mangle_prerouting`:
  - `type filter hook prerouting priority mangle; policy accept;`
  - no rules in the current configuration.

### Flowtable

- Name: `ft`.
- Hook: `ingress priority 0` (rendered as `priority filter` in the running ruleset).
- Devices: `lan2`, `lan3`, `lan4`, `phy0-ap0`, `phy1-ap0`, `wan`.
- Flags: `offload` (hardware offload is active).
- Counter is enabled.
- Observed conntrack entries include `[HW_OFFLOAD]`, so hardware offload is not merely configured; it is used by active flows.

### Firewall configuration

- `firewall.@defaults[0].input='REJECT'` in UCI, but the generated and running `input` chain has `policy drop`. The effective policy observed by nftables is `drop`.
- `flow_offloading='1'`
- `flow_offloading_hw='1'`
- LAN zone input is `ACCEPT`.
- `/etc/nftables.d/` contains only the default README and `10-custom-filter-chains.nft`, whose rules are commented out.
- `/usr/share/nftables.d/` contains only README; no `chain-pre`, `chain-post`, `table-pre`, or `table-post` files exist.
- No UCI `config include` section was present in the inspected firewall configuration.

### Policy Manager ownership state

- No `inet vpnmanager` table exists.
- No project mark `0x1000` usage was observed in nftables.
- No `ip rule` for mark `0x1000` exists.
- Routing table `1000` does not exist.
- Therefore the target currently has no Policy Manager-owned resources to conflict with fw4.

## 5. TPROXY-to-INPUT packet-path analysis

### Relevant path

1. LAN client traffic enters on `br-lan`.
2. Policy Manager's intended `inet vpnmanager` prerouting hook runs at priority `-145` (after fw4 mangle prerouting at priority mangle and before fw4 dstnat at priority dstnat).
3. Selected TCP/UDP traffic is sent through the TPROXY statement to the local transparent listener at `127.0.0.1:<port>`.
4. The packet is marked `0x1000`.
5. The packet then traverses the local `input` hook, where `inet fw4` has `policy drop`.

### Can a separate `inet vpnmanager` chain be sufficient?

No. `inet fw4` input is a base chain at the `input` hook with priority `filter`. A separate `inet vpnmanager` base chain at the same hook does not make fw4's drop ineffective. An accept verdict in the VPN Manager chain does not suppress the later fw4 base chain. Therefore a rule in a separate table cannot by itself admit TPROXY-delivered traffic through fw4's drop policy.

### Where must admission execute?

Admission must execute inside the `inet fw4` `input` chain, before its terminal drop/reject path. The installed template places `chain-prepend` input immediately after the loopback accept and before conntrack state handling, zone jumps, and `handle_reject`. A rule there can accept before fw4 rejects the packet.

### Supported fw4 extension mechanisms

The installed firewall4 supports these extension mechanisms:

1. Automatic include files:
   - `/usr/share/nftables.d/chain-pre/input/*.nft` (inserted at `chain-prepend` in the `input` chain)
   - `/usr/share/nftables.d/chain-post/input/*.nft` (inserted at `chain-append` in the `input` chain)
   - `/usr/share/nftables.d/chain-pre/forward/*.nft`
   - `/usr/share/nftables.d/chain-post/forward/*.nft`
   - `/usr/share/nftables.d/table-pre/*.nft` and `table-post/*.nft`
   - `/usr/share/nftables.d/ruleset-pre/*.nft` and `ruleset-post/*.nft`
   - `/etc/nftables.d/*.nft` (included inside the table at table scope)

2. UCI `config include` with:
   - `type 'nftables'`
   - `position 'chain-prepend'` or `'chain-append'`
   - `chain 'input'` or `'forward'`
   - `path` to an nftables file
   - optional `enabled`

### Input admission conclusion

A supported fw4 extension can admit TPROXY traffic without editing generated `inet fw4` rules manually. The correct extension point is `chain-prepend` in the `input` chain, exposed either by an automatic `chain-pre/input/*.nft` file or by a UCI include with `position 'chain-prepend'` and `chain 'input'`.

The admission rule must be narrowly scoped. It should match at least:

- ingress on `br-lan` (or the actual LAN bridge);
- the VPN Manager fwmark `0x1000`;
- the protocols actually redirected by Policy Manager.

It must not be a broad INPUT accept and must not be a listener-port exception. Because the listener is protected by the fwmark, ordinary LAN or WAN connections to the listener port remain subject to fw4's drop policy unless another independent rule accepts them.

### Admissibility status

- The mechanism is supported by the installed firewall4 version.
- Target activation remains unproven because no VPN Manager-owned TPROXY policy was applied on the router.
- If the include file or UCI include is malformed, fw4 reload can fail and leave the firewall empty. This is an operational risk for a future implementation, not a license to bypass validation.

## 6. Software and Hardware Flow Offload analysis

### Rule ordering

In the installed fw4 template, the `forward` chain is generated as:

1. `meta l4proto { tcp, udp } flow offload @ft;` (or `flow add @ft` in the running ruleset)
2. `chain-prepend` forward includes
3. conntrack established/related handling
4. firewall rules and zone jumps
5. `chain-append` forward includes

Therefore, every supported fw4 extension in the forward chain runs after the flow offload rule. A mark-based exclusion rule placed through a supported extension cannot prevent fw4 from adding an eligible flow to the flowtable.

### Can VPN-managed traffic be excluded while DIRECT keeps acceleration?

Not through a supported fw4 extension. The flow offload rule is unconditional for TCP and UDP and executes first. A later rule cannot retroactively remove a flow from the flowtable.

A separate `inet vpnmanager` base chain at a higher-priority forward hook (for example mangle) could run before fw4's filter forward chain. However, that would not change fw4's own rule. It could only alter conntrack state, such as marking flows as untracked, which would disable connection tracking and NAT for that traffic. That is not a supported fw4 extension and is not established as safe. It also does not solve the case where a flow was already offloaded.

For TPROXY-intercepted traffic, the original client-to-destination flow does not reach the forward hook at all; it is delivered to the local transparent listener. Therefore Flow Offload does not directly bypass TPROXY for an intercepted flow. The Flow Offload issue is mainly existing or changed flows: if a flow was already offloaded before a policy change, or if a device changes from DIRECT to VPN, the offloaded fast path can continue to bypass Policy Manager rules until the flowtable entry is removed.

### Software versus hardware

Software Flow Offload:

- Uses the same `ft` flowtable without `flags offload`.
- Packets bypass the classic forwarding path in software.
- Conntrack entries are marked as offloaded.
- Exclusion of an affected flow likely depends on deleting the conntrack entry and allowing the kernel to remove the software flowtable entry.
- This behavior is plausible but still requires target proof.

Hardware Flow Offload:

- Uses the same flowtable with `flags offload`.
- On this router, hardware offload is active; observed conntrack entries are `[HW_OFFLOAD]`.
- fw4 only enables hardware offload after `nft_try_hw_offload()` succeeds for all selected devices. On this target it succeeded.
- Hardware offload pushes forwarding into the device/driver fast path. Removing or excluding a flow may require more than conntrack deletion; driver or flowtable state may persist until timeout.
- Therefore hardware offload imposes stricter verification requirements than software offload.

### Flowtable devices

The flowtable devices are `lan2`, `lan3`, `lan4`, `phy0-ap0`, `phy1-ap0`, and `wan`. They are physical lower devices, not `br-lan`. This matters because Policy Manager intercepts at the L3 `br-lan` interface while hardware offload operates on the underlying devices. Target proof is needed for the interaction between these two paths.

### Separate conclusions for Flow Offload

- Ordinary DIRECT traffic can retain acceleration: supported by the existing fw4 design, because its forward flow remains eligible for the first flow offload rule.
- Excluding VPN-managed or changed flows from Flow Offload: not supported by a supported fw4 extension, because the flow offload rule runs first. Exclusion would require conntrack lifecycle handling or another mechanism outside the supported fw4 extension model.
- Software offload exclusion: conditionally plausible, pending exact conntrack deletion proof.
- Hardware offload exclusion: not established; stricter target verification is required.

## 7. Isolated test results

### Existing Policy Manager namespace tests

Command:

```text
unshare -rnm env PATH="$HOME/.cache/nft-tool:..." go test -count=1 -v -run "TestNamespaceTPROXY" ./internal/policy
```

Result: PASS.

- `TestNamespaceTPROXYPacketPath`: 6.64s PASS.
- `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`: 1.12s PASS.
- `TestNamespaceTPROXYForeignAndFW4Refusal`: 0.66s PASS.

Demonstrated behavior:

- Selected TCP reaches the transparent listener with the original destination preserved.
- Allowlisted UDP reaches the transparent listener.
- Non-allowlisted UDP, DNS, router-originated traffic, and non-selected client traffic go DIRECT.
- Listener loss causes terminal drop, not DIRECT fallback.
- Foreign nftables tables, hooks, marks, routes, and rules are not modified.
- Empty fw4 INPUT allows TPROXY traffic; fw4 INPUT drop causes refusal without mutating fw4.

### Host and unit checks already recorded for the current backend

- `go test -count=1 ./internal/policy` PASS on Windows.
- `go vet ./...` PASS on Windows and WSL2.
- `gofmt -l internal/policy` produced no output.
- `git diff --check` PASS.
- WSL2 full suite and race tests PASS.
- Namespace tests use isolated namespaces and do not alter host networking.

### Limitations of isolated tests

- Namespace tests run on WSL2 kernel `6.18.58`, not on the AX3000T kernel `6.12.112`.
- They cannot prove hardware flow offload behavior.
- They cannot prove `br_netfilter` target behavior because the module is absent on the target.
- They do not test fw4 reload, firewall stop, reboot, conntrack deletion, or actual Xray listener readiness.
- They do not prove that conntrack deletion removes hardware-offloaded flows.

## 8. Decision summary

| Requirement | Decision |
|---|---|
| Admit TPROXY traffic through existing fw4 INPUT policy drop using a supported fw4 extension | CONDITIONALLY SUPPORTED |
| A separate `inet vpnmanager` chain alone admitting TPROXY traffic through fw4 drop | UNSUPPORTED |
| Broad INPUT accept or listener-port exception | UNSUPPORTED |
| Mark-scoped admission through `chain-prepend` input | CONDITIONALLY SUPPORTED |
| Preserve ordinary DIRECT acceleration under Flow Offload | SUPPORTED |
| Exclude VPN-managed or changed flows from Flow Offload through a supported fw4 extension | UNSUPPORTED |
| Software Flow Offload exclusion via conntrack lifecycle | CONDITIONALLY SUPPORTED |
| Hardware Flow Offload exclusion | NOT ESTABLISHED |
| Software and hardware Flow Offload having different constraints | SUPPORTED (they require separate conclusions) |
| Exact integration changes required | ESTABLISHED (see Section 9) |

## 9. Exact integration changes that would eventually be required

If the owner later approves implementation, the smallest technically justified changes are:

1. Add a mark-scoped fw4 admission extension:
   - Use either `/usr/share/nftables.d/chain-pre/input/*.nft` or a UCI `config include` with `position 'chain-prepend'` and `chain 'input'`.
   - Accept only traffic with VPN Manager fwmark `0x1000` on the LAN bridge.
   - Do not add a broad INPUT accept.
   - Do not add a listener-port exception.
   - Validate the include before fw4 reload; a malformed include can leave the firewall empty.

2. Keep Policy Manager as the sole owner of `inet vpnmanager`, fwmark, ip rule, and routing table. Do not let the fw4 admission extension become a second policy owner.

3. Keep Policy Manager fail-closed:
   - Refuse activation unless the supported admission mechanism is proven.
   - Keep refusal when fw4 INPUT policy is drop and admission is not proven.
   - Keep `br_netfilter` refusal as-is.

4. Handle Flow Offload without disabling it:
   - Do not modify or disable Flow Offload globally.
   - For software offload, prove that exact conntrack deletion removes affected flows.
   - For hardware offload, perform an authorized target test before claiming exclusion works.
   - If hardware offload cannot be terminated safely, decide explicitly whether delayed policy application is acceptable or whether a different owner-approved mitigation is needed.

5. Resolve target verification gaps:
   - fw4 reload and firewall stop behavior.
   - conntrack deletion on a target with the `conntrack` package installed.
   - Xray transparent listener readiness detection without `ss` or `netstat`.
   - Hardware offload flow removal.
   - `br_netfilter` packet path on the target.

6. The production Xray transparent listener/readiness contract remains a separate blocker. This audit does not resolve it.

## 10. Confirmed facts, assumptions, and unresolved questions

### Confirmed facts

- Installed firewall4 version and source commit are established.
- fw4 INPUT policy is `drop` in both generated and running rulesets.
- `chain-prepend` input occurs before conntrack state handling and terminal reject.
- A separate `inet vpnmanager` chain cannot override fw4's drop.
- Supported fw4 extensions can inject into the fw4 input and forward chains.
- Flow Offload rule is first in the forward chain.
- Hardware offload is active on the target.
- `conntrack` and `ss`/`netstat` are not installed on the target.
- No Policy Manager-owned resources currently exist on the target.

### Assumptions

- The VPN Manager fwmark remains unique because Policy Manager checks mark occupancy during preflight.
- TPROXY-delivered packets retain the fwmark into the input hook.
- The Xray transparent listener can be protected by mark-scoped admission rather than port-scoped admission.
- Software flowtable entries can be removed by conntrack deletion. This is plausible but not yet proven on this target.

### Unresolved questions

- Whether the target kernel removes hardware-offloaded flows when their conntrack entries are deleted.
- Whether fw4 reload preserves or removes an include-based admission rule.
- Whether firewall stop flushes all tables, including `inet vpnmanager`, on this exact target.
- Whether `br_netfilter` is available as a loadable module on the target or permanently absent.
- Whether Xray listener readiness can be verified reliably without `ss` or `netstat`.
- Whether mark retention through TPROXY and input admission works on the target kernel.

## 11. Documentation changes

No ROADMAP or normative architecture document was changed. The findings are recorded as audit evidence and remain subject to target verification. No implementation or unrelated changes were made.
