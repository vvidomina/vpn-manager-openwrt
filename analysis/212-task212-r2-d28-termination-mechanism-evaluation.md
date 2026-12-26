# Task212-R2 — D-28 Existing Connection Termination: Mechanism Evaluation and Decision Package

> **Correction notice (2026-12-26, Task212-R2-Correction).** The original research and historical baseline below are preserved unchanged. This report is superseded in part by `analysis/212-task212-r2-correction-d28-xray-tachyon-api.md`. Superseded conclusions: (1) The executive summary, Candidate F, §6, §11 and §12 treat client-visible TCP RST/FIN and QUIC `CONNECTION_CLOSE` as mandatory or decisive for D-28; D-28 and REQ-204 do not require endpoint-level teardown. They require immediate policy change and termination only of affected existing connections; the approved architecture defines the mechanism as exact-filter deletion of matching conntrack entries (`analysis/10` §16.6, `analysis/11` §3.1 item 8). (2) The recommendation to apply the new policy and then refuse/report failed termination (executive summary, Candidate F, §8 matrix row and §11) is superseded: if exact safe identification and termination cannot be guaranteed, the whole policy mutation must be refused without applying or persisting a new policy. (3) §7.1 says Device Manager "stores" one preferred IPv4; IP is computed dynamically for the UI and is not persisted, and `Resolve` returns only MAC and mode. (4) §6.1's "roughly 13–30 minutes" TCP statement is replaced by the exact Linux 6.12.112 `ip-sysctl` statement (924.6 s hypothetical lower bound for `tcp_retries2=15`; `nf_conntrack_tcp_loose` defaults to 1). (5) §8's "Policy update succeeds, termination fails" row conflicts with whole-operation refusal. Other findings, including tuple-only deletion, probabilistic `CTA_ID`, irreversible partial deletion and the safety of refusal, remain valid; the Tachyon/Xray comparison and corrected mutation-path analysis are added in the correction report.

Date: 2026-12-25
Status: read-only research deliverable. No implementation, no normative change.
Scope: D-28 / REQ-204 / REQ-212 / REQ-213 / TV-05 / scenarios 267 and 272.

## 1. Executive summary

D-28 requires immediate application of a device-policy change, termination of only the affected established connections, preservation of unrelated devices' connections, no global conntrack flush, exact identification of affected connections, and refusal when safe identification cannot be guaranteed.

This report evaluates whether any mechanism available in the accepted VPN Manager architecture and target stack can satisfy that contract. It treats identification and client-visible termination as separate problems.

Conclusion: **No candidate currently satisfies the strict D-28 contract in full.** The strongest available primitive is kernel ctnetlink deletion with an optional `CTA_ID` compare-and-delete check. It can reduce, but not eliminate, the same-tuple replacement race. It does not solve device-to-flow attribution, partial failure reporting, or client-visible TCP/UDP/QUIC termination. Native tuple-only deletion does not satisfy the identity requirement. nftables can tag and reject packets, but cannot delete conntrack entries or terminate idle flows. TCP RST injection can improve client-visible behaviour for active TCP packets only. UDP and QUIC cannot be "terminated" by conntrack deletion; deletion only removes state and may cause NAT rebinding or timeout.

Recommendation: **Do not proceed to implementation of immediate affected-connection termination as a strict D-28 feature.** Keep the accepted fail-closed behaviour: apply the new policy where the accepted architecture already permits it, refuse exact connection termination when safe identification, enumeration, acknowledgement, or client-visible termination cannot be guaranteed, and report the refusal through the existing diagnostics/state model. If the owner wants a weaker behaviour, an explicit owner decision is required to redefine D-28 as best-effort or policy-only enforcement.

This report does not implement anything and does not change D-28, REQ-204, or any other accepted decision.

## 2. Verified baseline and prior evidence

### 2.1 Repository state

- Branch: `work`
- HEAD: `ee0a72f1abfefb11cc27fcb2ca0d2f916eaac041`
- `origin/work`: same
- `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- Tracked working tree was clean before this task, except protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
- Only permitted repository change for this task: creation of this report.

### 2.2 Prior evidence reused

Task212-R1 report exists and was verified:

`analysis/212-task212-r1-correction-exact-version-conntrack-verification.md`

Its source-level findings are reused as prior evidence:

- Native `conntrack -D` is dump-then-delete, not one atomic operation.
- The dump parser stores `CTA_ID`.
- The delete request builder does not emit `CTA_ID`.
- The kernel deletes by tuple and zone when `CTA_ID` is absent.
- A same-tuple replacement can be deleted.
- Kernel `CTA_ID` is a 32-bit almost-unique pseudo-ID, not a generation counter.
- Deletion is irreversible and can be partial.

This report independently re-checks the relevant code paths where needed, but does not repeat the full exact-version source audit of Task212-R1.

### 2.3 Exact versions used

| Component | Version | Evidence |
|---|---|---|
| Linux kernel | 6.12.112 | OpenWrt `kernel-6.12` declaration and archive hash |
| OpenWrt | 25.12.6 | release notes and image metadata |
| conntrack-tools | 1.4.8-r1 | package recipe and archive hash |
| libnetfilter_conntrack | 1.1.0-r1 | package recipe and archive hash |
| firewall4 | commit `b6e5157527d361f99ad52eaa6da273cb0f2dfd59` | OpenWrt 25.12 package recipe |
| Xray | v26.11.9 | task baseline; not directly relevant to conntrack |

Evidence labels used in this report:

- DOCUMENTED: from official documentation.
- SOURCE-VERIFIED: from exact-version source code.
- HOST-TESTED: actually tested on the development host. None claimed here unless stated.
- TARGET-TESTED: actually tested on AX3000T. None claimed here.
- INFERRED: reasoned from documented/source facts.
- UNVERIFIED: not established.

No HOST-TESTED or TARGET-TESTED claim is made in this report.

### 2.4 Current implementation baseline relevant to D-28

Inspected current code:

- `internal/policy/backend.go`: applies/removes/restores nftables/ip rules and route. It has no conntrack termination step.
- `internal/policy/coordinator.go`: serializes policy mutation through `mu`; calls `Backend.Apply`/`Disable`; no flow enumeration or termination.
- `internal/devices/manager.go`: owns `devices.json`, mode changes, audit, IP observation. `SetMode` persists mode and audit only. It does not call Policy Coordinator.
- `internal/txn/txn.go`: Transaction Manager is a stub; `Begin` returns `VM_ERR_UNSUPPORTED`.
- `internal/ubus/registry.go` and API surfaces expose policy and device operations, but no connection-termination operation.
- Preflight/capability checks are specified by REQ-214 but not implemented as a connection-termination capability gate.

Therefore the complete D-28 operation is not implemented. The current architecture has a policy mutation path and a device mode path, but no termination owner, no flow enumeration interface, no exact identity primitive, and no Transaction Manager implementation.

## 3. Complete D-28 operation and dependency chain

The required operation, reconstructed from accepted architecture and requirements:

1. Device policy mutation is requested.
   - Owner: Device Manager for persisted device mode; API/Core for request validation and authorization.
   - Existing path: `devices.SetMode` validates MAC and mode, loads records, compares old/new, persists `devices.json`, writes audit.
   - Gap: `SetMode` does not determine effective policy delta and does not invoke Policy Coordinator. Accepted ownership prohibits direct Device Manager -> Policy Coordinator callbacks.

2. Determine old and new effective policy.
   - Owner: Policy Manager (`Decide`), using Device Manager `Resolve` output and runtime state.
   - Existing path: Policy Manager computes route class and generation.
   - Gap: no explicit "affected device" delta object is produced for termination.

3. Identify affected device traffic.
   - Owner: Policy Manager / Transaction Manager in the accepted design; currently undefined.
   - Input needed: affected device MAC, old mode, new mode, and all current IPv4 addresses attributable to that MAC.
   - Gap: Device Manager resolves only one preferred IP per MAC and does not expose all addresses, stale mappings, or address history.

4. Identify affected established flows.
   - Owner: a future connection-termination component, not currently present.
   - Input needed: exact conntrack tuples/zones and stable identity for each flow.
   - Gap: no enumeration interface, no conntrack capability, no identity primitive.

5. Apply the new policy.
   - Owner: Policy Manager Backend.
   - Existing path: `Backend.Apply` installs nftables table/rules, ip rule/route and TPROXY listener checks.
   - This step can be immediate and is mostly reversible before commit, except external side effects.

6. Terminate only affected flows.
   - Owner: future termination component, invoked by Transaction/Policy Manager.
   - Required mechanism: exact conntrack deletion or equivalent.
   - Gap: no safe primitive currently available; native tuple-only deletion is not identity-preserving.

7. Verify outcome.
   - Owner: Policy/Transaction Manager plus Diagnostics.
   - Required checks: affected flows removed, unrelated flows present, no global flush, policy generation applied.
   - Gap: no verification interface; partial deletion cannot be distinguished reliably with native tooling.

8. Publish final state and diagnostics.
   - Owner: Core/State Manager, API, UI.
   - Existing path: state and policy facts are published separately (REQ-212).
   - Gap: no termination result fact is defined.

### 3.1 Serialization and ownership

- Device mutation is serialized by Device Manager `mu`.
- Policy mutation is serialized by Policy Coordinator `mu`.
- There is no cross-component transaction. Device mode persistence and policy application are separate writes.
- Transaction Manager is specified but unimplemented, so partial system changes are currently possible at the architecture boundary.
- Accepted ownership says Device Manager must not call Policy Coordinator directly. Any D-28 implementation must introduce the approved mediation path (Core/Transaction Manager), not a direct callback.

### 3.2 Reversibility

| Operation | Reversible? | Notes |
|---|---|---|
| Persist device mode | Conditionally | Can restore previous bytes if audit fails, as `saveAuditedLocked` demonstrates. |
| Apply nftables/ip rule/route | Mostly | Can remove table/rules/route. External packets already processed are not undone. |
| Delete conntrack entry | No | Irreversible; cannot restore client session or NAT binding. |
| Send TCP RST | No | Irreversible endpoint-visible event. |
| Publish state | Conditionally | Can publish corrected state later. |

No rollback can restore a terminated client session. This is a hard constraint for failure handling.

### 3.3 Partial failure representation

A D-28 operation can fail at multiple points. Required representation:

- `desired_policy_generation` vs `applied_policy_generation` (already required by REQ-212).
- Affected device set requested.
- Affected flow set enumerated.
- Termination attempted count / succeeded count / failed count / unknown count.
- Refusal reason and evidence level.
- Whether policy was applied despite termination failure.
- Whether retry is safe.

Retry safety rules:

- Re-running policy apply must be idempotent where possible.
- Re-running termination must not assume that a previously deleted flow is still absent; a new flow with the same tuple may have been created.
- A retry must not repeat irreversible actions blindly; it must re-enumerate and compare identity before action.
- If identity cannot be compared, retry is unsafe and must be refused.

## 4. Candidate mechanism comparison

### 4.1 Candidate A — Native conntrack tuple-only deletion

Mechanism: `conntrack -D` with filters such as source/destination IP, ports, protocol, mark, label, zone. It dumps entries and sends one delete request per matching entry.

Identity guarantee: NOT GUARANTEED. The kernel deletes by tuple and zone, not by connection instance.

Race-safety: NOT GUARANTEED. A same-tuple replacement created after dump can be deleted.

Client-visible termination:
- TCP: NOT GUARANTEED. Deletion sends no RST/FIN. The client usually hangs and retransmits; if later packets are blocked, TCP may take roughly 13-30 minutes to fail. If new policy permits the flow, re-pickup may continue under a new conntrack entry.
- UDP: NOT GUARANTEED. No L4 teardown signal exists. Application timers are the only signal.
- QUIC/Hysteria2: NOT GUARANTEED. Deletion removes NAT binding; QUIC may survive via NAT rebinding/path validation or time out.

Device-to-flow attribution: CONDITIONAL. Requires complete and current IP attribution for the device, including all IPv4 addresses and stale mappings.

Partial failure: NOT GUARANTEED recoverable. Sequential per-entry deletion; earlier deletions remain after later failure. `ENOENT` is suppressed and printed entries are still counted.

Privileges/dependencies: requires `conntrack` package (not default on target), `kmod-nf-conntrack-netlink`, `CAP_NET_ADMIN`.

OpenWrt compatibility: CONDITIONAL. Package is available in the 25.12 feed and depends on the required kmod. fw4 does not invoke conntrack and does not clear conntrack on reload.

Conclusion: Does not satisfy D-28's exact identification requirement. Suitable only as a coarse state-removal primitive, not as identity-preserving termination.

### 4.2 Candidate B — Netlink deletion with CTA_ID compare-and-delete

Mechanism: a userspace netlink client sends `IPCTNL_MSG_CT_DELETE` with `CTA_TUPLE_ORIG`/`CTA_TUPLE_REPLY`, `CTA_ZONE`, and `CTA_ID`. The kernel validates `CTA_ID` after tuple lookup and before `nf_ct_delete`.

Identity guarantee: CONDITIONAL. `CTA_ID` is an additional guard, but it is not a strict generation counter. It is a 32-bit siphash of `nf_conn` pointer, master pointer, net namespace, and original tuple. Mismatch prevents deletion. Collision or object-address reuse can defeat it.

Race-safety: CONDITIONAL. It can prevent deletion of a same-tuple replacement in the common case, but not with strict certainty.

Client-visible termination: same as Candidate A. NOT GUARANTEED. Deletion does not send RST/FIN.

Device-to-flow attribution: CONDITIONAL. Still requires complete IP-to-flow mapping and enumeration.

Partial failure: CONDITIONAL at best. Per-entry ACKs can be observed, but dump-to-delete enumeration remains non-atomic. A custom client could report per-entry results better than the native CLI, but cannot make the whole operation atomic.

Privileges/dependencies: kernel support present in 6.12.112; requires `CAP_NET_ADMIN`. Implementation requires a netlink client. The accepted task explicitly does not authorize implementing a custom netlink client. Using `libnetfilter_conntrack` 1.1.0 as-is does not emit `CTA_ID`, so a wrapper or direct netlink construction would be needed.

OpenWrt compatibility: CONDITIONAL. No package dependency beyond kernel module, but implementation complexity and maintenance cost are higher.

Conclusion: This is the strongest identity-related primitive available without kernel changes. It still does not satisfy strict D-28 because identity is probabilistic, termination is not client-visible by itself, and attribution/enumeration remain unproven.

### 4.3 Candidate C — nftables tagging plus targeted deletion

Mechanism: use nftables to set `ct mark`, `ct label`, or `ct zone` on affected flows, then delete by those filters from userspace. nftables can also match `ct id`.

Identity guarantee: NOT GUARANTEED by tagging alone. Marks/labels/zones are mutable attributes, not unique identities.

Race-safety: CONDITIONAL only if combined with Candidate B and stable tagging before enumeration.

Client-visible termination: NOT GUARANTEED. nftables cannot delete conntrack entries.

Additional facts:
- nftables can match `ct state`, `ct mark`, `ct zone`, `ct id`.
- nftables writable conntrack keys are `mark`, `event`, `label`, `zone` only.
- There is no `ct delete`, `ct kill`, or `ct reset` statement.
- `notrack` only marks a packet untracked before lookup; it does not remove an entry.

Conclusion: Useful as supporting infrastructure for filtering and future attribution, but not a termination mechanism. It cannot satisfy D-28 alone.

### 4.4 Candidate D — TCP RST injection via nftables `reject with tcp reset`

Mechanism: nftables rule matches affected flow packets and uses `reject with tcp reset`. fw4 already generates such rules for REJECT policy.

Identity/flow matching: CONDITIONAL. It acts on packets traversing a hook, not on stored entries. It does not identify a flow instance in conntrack.

Race-safety: NOT APPLICABLE to deletion; packet-path only.

Client-visible termination:
- TCP: CONDITIONAL. An RST is sent in response to a matched packet. This can immediately terminate an active TCP attempt or data transfer. Idle flows receive no RST until a packet arrives.
- UDP: NOT APPLICABLE. No RST equivalent.
- QUIC: NOT APPLICABLE at L4. QUIC termination requires endpoint-level CONNECTION_CLOSE or Stateless Reset.

Additional limitation: `reject` does not delete the conntrack entry. The entry remains until timeout or natural close. Combining deletion and `reject` can improve TCP behaviour for active packets but can also create races if a replacement flow arrives.

Conclusion: Can improve client-visible TCP termination for active flows, but cannot satisfy D-28 alone and does not cover UDP/QUIC.

### 4.5 Candidate E — Policy-generation / avoid deleting state

Mechanism: make the new policy apply only to new connections and leave existing connections untouched, or reclassify flows by marks without deletion.

Identity guarantee: NOT APPLICABLE to termination.

Client-visible termination: NOT APPLICABLE. Existing connections are not terminated.

Conclusion: Violates D-28's explicit requirement to terminate affected existing connections. Not acceptable without an owner decision changing D-28.

### 4.6 Candidate F — Refusal / deferred enforcement

Mechanism: apply the new policy where safe, but refuse exact connection termination when safe identification, enumeration, acknowledgement, or client-visible termination cannot be guaranteed. Report the refusal and required capability state.

Identity guarantee: STRICT for the refusal path: no unsafe deletion is performed.

Race-safety: STRICT for the refusal path.

Client-visible termination: NOT APPLICABLE; no termination is performed, so no false claim of termination.

Compatibility: STRONG. Aligns with REQ-213/REQ-214 and existing fail-closed principles.

Conclusion: This is the only candidate that strictly preserves safety under the current contract. It does not satisfy D-28's positive termination requirement, but it avoids violating D-28's safety constraints.

## 5. Identity and race-safety analysis

### 5.1 Native tuple-only deletion

Lookup key: tuple + zone + net namespace. No identity comparison. A replacement flow with the same tuple/zone is indistinguishable from the original. Therefore:

- STRICT: no.
- CONDITIONAL: no.
- NOT GUARANTEED: yes.

### 5.2 CTA_ID compare-and-delete

`CTA_ID` is validated only if present. It is a siphash-derived 32-bit value. Its inputs are stable for the entry's lifetime, so it can identify the same entry across a dump and delete. However:

- It is not globally unique by construction.
- Object-address reuse can reproduce an input.
- A replacement connection can share tuple and net namespace inputs.
- 32-bit collisions are possible.
- The kernel returns `-ENOENT` on mismatch, indistinguishable from "no such entry".

Therefore CTA_ID is a compare-and-delete guard, not strict identity. It improves the common case but cannot be called strict.

### 5.3 RCU and reference counting

`nf_conntrack_find_get` protects object lifetime and re-checks the tuple after incrementing the reference. This prevents use-after-free and ensures the found object is stable during deletion. It does not prove that the found object is the same instance that was enumerated earlier. Lifetime safety is not identity.

### 5.4 Enumeration completeness

Dump and delete are separate operations. The dump cursor can be interrupted by receive errors or message size limits. The native CLI suppresses `ENOENT` and still prints/counters entries. Therefore success does not prove that every intended entry was enumerated or deleted. A custom client could improve reporting but cannot make dump-plus-delete atomic.

## 6. Client-visible TCP/UDP termination analysis

### 6.1 TCP

Source facts:
- conntrack deletion removes state; it does not send TCP RST or FIN.
- TCP sockets at endpoints are untouched.
- If deletion occurs and later packets are blocked, the client retransmits. Default `tcp_retries2` is 15, corresponding to roughly 13-30 minutes before failure.
- If `nf_conntrack_tcp_loose` is enabled, a later packet can create a new entry and re-evaluate NAT/policy.
- If the new policy permits the flow, re-pickup may continue under new rules without an endpoint-visible reset.
- A NAT rebinding can cause the peer to see a different source port and send its own RST.

Conclusion: "Termination" of a TCP session is not achieved by conntrack deletion alone. At best, deletion causes a hang or a policy transition. Immediate client-visible termination requires endpoint or packet-path action such as `reject with tcp reset`, which only affects packets that actually traverse the hook.

### 6.2 UDP

- UDP has no state machine and no FIN/RST.
- Deletion is pure table bookkeeping.
- Default timeouts: 30 seconds for normal UDP, 120 seconds for detected streams.
- The next datagram creates a new entry and re-runs NAT.
- No ICMP or RST is generated by deletion.

Conclusion: For UDP, "termination" can only mean removal of conntrack/NAT state and possible blocking of future packets. The application may continue until its own timeout.

### 6.3 QUIC / Hysteria2

- QUIC runs over UDP and has no TCP RST/FIN.
- QUIC supports connection migration and NAT rebinding through connection IDs and path validation.
- QUIC Stateless Reset can only be sent by a peer holding the stateless-reset token.
- Hysteria2 uses UDP and supports port hopping, which is designed to be transparent to upper layers.

Conclusion: Deleting a router conntrack entry for a QUIC/Hysteria2 flow does not terminate the QUIC connection. It may cause NAT rebinding, packet loss on blocked ports, or eventual idle timeout. It cannot be described as session termination.

### 6.4 nftables `reject` vs `reset`

- `reject with tcp reset` sends a TCP RST for the matched packet and then drops it.
- The nftables `reset` statement resets counters/quotas or TCP options; it does not delete conntrack entries.
- There is no nftables statement that deletes or resets a conntrack entry.

Conclusion: RST injection is packet-path only and does not remove conntrack state.

## 7. Device-to-flow attribution analysis

This is a separate and currently unsolved problem.

### 7.1 Current attribution data

Device Manager stores:
- MAC address.
- One preferred IPv4 address per MAC, selected by precedence: fresh neighbor > DHCP lease > neighbor hint.
- Presence.
- Mode.

It does not store:
- All IPv4 addresses for a MAC.
- IPv6 addresses (v1 has no IPv6 rules).
- Address history or stale mappings.
- Per-flow tuples.
- Connection IDs.
- NAT bindings.

### 7.2 Attribution requirements for D-28

To terminate only affected flows, an implementation must enumerate all conntrack entries whose source or destination IP is currently attributable to the affected device. This requires:

- Complete current IP set for the MAC.
- Handling DHCP changes and stale ARP/neighbor entries.
- Handling multiple IPv4 addresses.
- Handling address reuse by another device.
- Handling NAT, so both original and reply tuples may need inspection.
- Handling flow offload, where entries may be offloaded but still deletable in kernel 6.12.

### 7.3 Attribution risks

- The preferred IP may be stale after DHCP change.
- A device may have multiple IPs; only one is stored.
- Address reuse can attribute another device's flows to the changed device.
- NAT can make the device's flows appear under the router's external IP in reply direction.
- Conntrack zones are not used by VPN Manager; all flows are in zone 0, so zone cannot disambiguate devices.
- Marks are not currently set by VPN Manager policy in a way that identifies device flows.

Conclusion: Exact device-to-flow attribution is not established by current architecture. It is a prerequisite for any strict D-28 implementation.

## 8. Failure and partial-result matrix

| Scenario | Candidate A | Candidate B | Candidate D | Refusal |
|---|---|---|---|---|
| No matching flow | Reports entry as processed; cannot distinguish absence | Returns no match per tuple; can report | No packet to reject | Safe; no action |
| Flow disappears before action | `ENOENT` suppressed; counted as processed | Returns `-ENOENT`; no deletion | No packet | Safe |
| Same-tuple replacement | Deletes replacement; unsafe | Usually refuses; probabilistic | Packet-path only | Safe |
| Partial deletion | Irreversible; cannot distinguish | Better reporting possible; still non-atomic | Irreversible RSTs | Safe |
| Netlink timeout/interruption | Earlier deletions remain | Earlier deletions remain | Earlier RSTs remain | Safe |
| Missing utility/module | Refuse activation (REQ-214) | Refuse if kernel/netlink unavailable | Refuse if nft unavailable | Safe |
| Permission failure | Refuse | Refuse | Refuse | Safe |
| Policy update succeeds, termination fails | Must report mismatch; no rollback of policy unless transaction design says so | Same | Same | Safe |
| Termination partially succeeds, publication fails | Must report partial/unknown state; no fake success | Same | Same | Safe |
| Retry after partial completion | Re-enumerate; identity uncertain | Re-enumerate; compare CTA_ID | Packet-path only | Safe |

Important: rollback must never be described as restoring terminated client sessions. Rollback can restore policy configuration, not network sessions.

## 9. Resource, privilege and OpenWrt compatibility assessment

### 9.1 Privileges

- conntrack deletion requires `CAP_NET_ADMIN` in the network namespace.
- nftables changes require `CAP_NET_ADMIN`.
- Target is a single network namespace; no namespace isolation complexity.

### 9.2 Package and flash impact

- `conntrack` is not in default target images. Installing it adds package and kmod dependencies.
- `kmod-nf-conntrack-netlink` is pulled by `libnetfilter-conntrack`.
- nftables and fw4 are already present.
- A custom netlink client would add implementation and maintenance cost; not authorized by this task.

### 9.3 CPU and memory

- Dumping and deleting many entries can be expensive on a router with large conntrack tables.
- Per-entry netlink requests scale with number of affected flows.
- No global flush is permitted, so filtering must be precise.
- Flow offload may make enumeration/deletion more complex, but kernel 6.12 supports ctnetlink deletion of offloaded entries (INFERRED from documented kernel behaviour; not target-tested).

### 9.4 OpenWrt integration

- fw4 owns `inet fw4`; VPN Manager owns separate `inet vpnmanager`.
- fw4 does not clear conntrack on reload/restart.
- fw4 REJECT policy can emit TCP RST, but only for packets matching its rules.
- conntrack helpers are managed by fw4 and depend on kmods; not directly relevant to deletion.
- No OpenWrt component provides exact connection-instance deletion.

## 10. Requirements traceability

| Requirement / Item | Candidate A | Candidate B | Candidate D | Refusal |
|---|---|---|---|---|
| D-28 immediate application | Policy can apply; termination unsafe | Policy can apply; termination conditional | Policy can apply; RST only active packets | Policy can apply; termination refused |
| D-28 only affected connections | NOT GUARANTEED | CONDITIONAL | NOT GUARANTEED | STRICT for no-action |
| D-28 preserve unrelated connections | NOT GUARANTEED | CONDITIONAL | CONDITIONAL | STRICT |
| D-28 no global flush | Supported by filters | Supported by filters | Supported | Supported |
| D-28 exact identification | NOT GUARANTEED | CONDITIONAL | NOT APPLICABLE | STRICT refusal |
| D-28 refusal when unsafe | Supported | Supported | Supported | Supported |
| REQ-204 (scenario 267) | Fails strict identity | Partial/conditional | Fails client-visible UDP/QUIC and idle TCP | Refusal keeps safety; may fail positive expectation |
| REQ-212 separate state facts | Can report attempted/failed | Can report per-entry | Can report RST attempts | Can report refusal |
| REQ-213 evidence levels | Must label unverified | Must label conditional | Must label conditional | Strong |
| TV-05 exact connection termination | Not satisfied | Not fully satisfied | Not sufficient | Safe refusal |
| Scenario 272 capability preflight | Required | Required | Required | Required |

Conclusion: No candidate satisfies all of D-28/REQ-204 strictly. Candidate B is the only one that can be described as conditionally improving identity, but only under explicit limitations and with an unimplemented custom netlink client.

## 11. Recommendation

### 11.1 Recommended position

1. Do not implement native tuple-only deletion as if it satisfied D-28.
2. Do not claim that conntrack deletion terminates TCP/UDP/QUIC client sessions.
3. Treat Candidate B as a possible future, explicitly limited mechanism only if the owner approves:
   - a custom or extended netlink client that emits `CTA_ID`;
   - acceptance of probabilistic identity;
   - acceptance that UDP/QUIC are not terminated at L4;
   - acceptance that TCP idle flows may not receive RST;
   - implementation of complete device-to-flow attribution;
   - per-entry result reporting and retry rules.
4. Keep the accepted fail-closed behaviour: if exact safe identification or termination cannot be guaranteed, refuse the termination operation and report the reason.
5. Keep policy application and connection termination as separate, explicitly reported facts.

### 11.2 Is D-28 implementable now?

No, not as a strict guarantee with the current architecture and available mechanisms. A strictly safe implementation would require at least:
- a proven exact device-to-flow attribution method;
- a proven identity-preserving deletion primitive or an accepted probabilistic one;
- a proven client-visible termination method for TCP, UDP and QUIC, or an accepted definition of "termination" that does not imply endpoint session closure;
- a Transaction Manager implementation with partial-failure reporting and retry rules;
- target verification on AX3000T.

None of these are currently available or authorized.

## 12. Explicit owner decisions required

1. Whether D-28 may be reinterpreted from "terminate client sessions" to "remove conntrack/NAT state and apply policy", given that no RST/FIN is sent for TCP and no signal exists for UDP/QUIC.
2. Whether probabilistic CTA_ID identity is acceptable, or whether strict identity is mandatory.
3. Whether a custom netlink client is authorized despite the task boundary that currently forbids implementing one.
4. Whether device-to-flow attribution may be limited to one preferred IP per MAC, or must include all addresses and stale mappings.
5. Whether idle TCP flows may be left to time out after policy change.
6. Whether QUIC/Hysteria2 flows may be left to NAT rebind or idle-timeout.
7. Whether refusal is acceptable as the default when any part of the D-28 chain cannot be proven.
8. Whether D-28 remains a v1 requirement or becomes a later-phase capability.

## 13. Proposed implementation scope and acceptance criteria

No implementation is proposed as approved. If, and only if, the owner explicitly approves a limited mechanism, the following scope would be the smallest defensible one:

Scope:
- Add capability detection for `conntrack`/netlink and required kernel support (REQ-214).
- Implement device-to-flow attribution only after an approved data model for all device IPs.
- Implement per-entry netlink compare-and-delete with `CTA_ID` and per-entry result reporting.
- Report termination results separately from policy state (REQ-212).
- Do not send or claim RST for UDP/QUIC.
- Optionally use nftables `reject with tcp reset` for active TCP packets under a separate, explicitly approved packet-path policy.
- Preserve fail-closed refusal.

Acceptance criteria for such a future implementation:
- Only affected device flows are removed.
- Unrelated device flows remain.
- No global conntrack flush.
- Each deletion is attempted only after identity comparison.
- Partial results are reported, not hidden.
- Retry does not repeat successful irreversible actions without re-enumeration.
- TCP/UDP/QUIC behaviour is documented as state removal, not session closure, unless an approved RST mechanism is used.
- Target verification on AX3000T is completed before claiming support.

## 14. Sources, exact versions and unresolved questions

### 14.1 Sources

- `analysis/212-task212-r1-correction-exact-version-conntrack-verification.md`
- `analysis/10-stage2-architecture.md`
- `analysis/11-stage2-component-contracts.md`
- `analysis/12-stage2-ubus-api.md`
- `analysis/13-stage2-data-models.md`
- `analysis/14-stage2-decisions.md`
- `analysis/17-requirements-matrix.md`
- `analysis/18-priority-model.md`
- `analysis/20-state-machines.md`
- `analysis/21-conflicts-risks-open-questions.md`
- `analysis/23-test-plan.md`
- `analysis/52-runtime-integration-plan.md`
- `analysis/76-project-build-flags-audit.md`
- `internal/policy/backend.go`
- `internal/policy/coordinator.go`
- `internal/devices/manager.go`
- `internal/txn/txn.go`
- conntrack-tools 1.4.8 source
- libnetfilter_conntrack 1.1.0 source
- Linux 6.12.112 source
- OpenWrt 25.12.6 package metadata
- firewall4 source at the pinned commit
- Official netfilter/nftables documentation
- RFC 9000
- Hysteria 2 documentation

### 14.2 Unresolved questions

- Actual client-visible behaviour on target hardware remains UNVERIFIED.
- Actual same-tuple replacement behaviour remains UNVERIFIED.
- Complete device-to-flow attribution remains UNVERIFIED.
- Target availability and version of `conntrack` remain UNVERIFIED.
- Netlink dump completeness under load remains UNVERIFIED.
- Whether an owner-approved limited mechanism should exist remains UNDECIDED.

No implementation was performed. No accepted decision was changed.
