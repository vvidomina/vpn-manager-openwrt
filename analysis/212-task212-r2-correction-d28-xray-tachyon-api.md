# Task212-R2-Correction — D-28 Mechanism Audit and Tachyon/Xray Comparison

Date: 2026-12-26
Status: read-only research and documentation correction. No implementation, no normative change, no router operation.
Branch: `work`. Starting commit: `16107d1a2ebfdcf3986903b60623b2b592e686e1`. `main`: `4ce3471c5468049f7b92ef388629e0520783b4af`.
Scope: D-28 / REQ-204, with traceability to REQ-212, REQ-213, REQ-214, TV-05, scenarios 267 and 272, D-06 and the component contracts.

Evidence labels used in this report:

- **DOCUMENTED**: stated in an approved normative document or official documentation.
- **SOURCE-VERIFIED**: proven by reading the exact-version source code at a recorded path and line range.
- **HOST-TESTED**: a test was executed on the development host. None is claimed here.
- **TARGET-TESTED**: a test was executed on the AX3000T. None is claimed here.
- **INFERRED**: reasoned from source-verified or documented facts.
- **UNVERIFIED**: not established.

Source inspection is not a runtime test. This report makes no HOST-TESTED or TARGET-TESTED claim.

## 1. Executive summary

The published Task212-R2 report correctly identified that native tuple-only `conntrack -D` is not identity-preserving and that `CTA_ID` is only a probabilistic guard. It also contained four material errors or unresolved conflicts, which this report corrects:

- **M-01 (normative misinterpretation).** R2 treated client-visible TCP RST/FIN and QUIC `CONNECTION_CLOSE` as mandatory parts of D-28 and used their absence to declare the mechanism insufficient. D-28 and REQ-204 do not require endpoint-level signals. The approved architecture defines termination as exact-filter deletion of the affected existing conntrack entries. Endpoint behaviour (TCP timeout, UDP or QUIC survival) is an observed consequence and an implementation/verification detail, not an additional requirement. The D-28 warning itself says connections "могут быть разорваны" (may be broken).
- **M-02 (failure-semantics error).** R2 recommended applying the new policy and then refusing or reporting failed connection termination. This conflicts with D-28/REQ-204: if exact safe identification and termination cannot be guaranteed, the policy mutation must be refused as a whole. A new policy must not be applied or persisted and then merely reported as having failed termination. Desired-state persistence, effective-policy application, irreversible conntrack deletion and transaction commit are separate steps; rollback can restore policy configuration, never a deleted connection or NAT binding.
- **M-03 (factual error and conflict).** The exact conntrack-tools 1.4.8 source resolves the ENOENT conflict. `mnl_nfct_delete_cb` suppresses per-entry `ENOENT` and returns `MNL_CB_OK`; the command therefore exits successfully when no other error occurs. Other delete errors call `exit_error` and terminate the process, after earlier entries may already have been deleted. On the `ENOENT` path the callback jumps to `done` before formatting `buf`, so it prints an uninitialized buffer, not the entry; it still increments the printed counter. R1's statement that the entry is still printed is corrected.
- **M-04 (imprecise technical statement).** R2 attributed a "roughly 13–30 minutes" TCP failure window to default `tcp_retries2 = 15`. Linux 6.12.112 documents a hypothetical timeout of 924.6 s as a lower bound for that value, with the effective timeout at the first RTO that exceeds it. Conntrack deletion starts no endpoint timer and sends no signal; continued packet delivery can leave the connection working.

New exact-version findings:

- **Conntrack tools/kernel.** libnetfilter_conntrack 1.1.0 parses `CTA_ID` from dumps but `nfct_nlmsg_build` never emits `CTA_ID`, so `conntrack -D` cannot use kernel compare-and-delete. Linux 6.12.112 checks `CTA_ID` only when the request includes it; `nf_ct_get_id()` is a 32-bit siphash pseudo-ID of `nf_conn` pointer, master pointer, net namespace and original tuple (zone is not an input), with no generation counter. Tuple+zone+ID prevents replacement deletion in normal churn but is probabilistic, not absolute.
- **Tachyon.** Tachyon persists its routing-profile state before applying the core change. Its `kick_stale_connections()` closes tachyon-core (Clash-style) application sessions by chain/outbound-tag matching, caps processing at 256, ignores every list/delete error, matches all connections when `affected_tags` is empty, closes all connections in `all` mode, and can fall back from deep reload to a cold core restart. It does not remove Linux conntrack entries. It is a comparative reference and does not satisfy D-28.
- **Xray v26.11.9.** Upstream has no active-connection enumeration, no stable connection handle, no per-connection or filtered close API, and no routing-event-to-closable-session mapping. The registered `RoutingService` is constructed with a nil routing-stats channel, so `SubscribeRoutingStats` returns "Routing statistics not enabled." Even with a channel, it is an event stream with no connection handle or close method. Current VPN Manager code enables only `ObservatoryService` and does not use `RoutingService`.
- **VPN Manager path.** `vpnmanager.devices.set_mode` only persists `devices.json` and audits the change; it does not trigger Policy Manager reconciliation, and production code contains no conntrack handling. Device Manager resolves one dynamic IPv4 per MAC for the UI only; `Resolve` returns only MAC and mode. `Decide`/`RequestInterception` are specified in `analysis/11` but absent from the current Go interface. Transaction Manager is a stub.

Conclusion: no current candidate is proven to satisfy D-28 in full. The safest current position is strict refusal of the whole policy mutation when exact safe identification and termination cannot be guaranteed. D-28 remains approved and unchanged; M-05 remains open; TV-05 remains NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete.

## 2. Repository and exact-version baseline

### 2.1 Repository state

Verified before editing: repository root is the workspace root; branch `work`; HEAD `16107d1a2ebfdcf3986903b60623b2b592e686e1`; `origin/work` equals HEAD; `main` and `origin/main` are `4ce3471c5468049f7b92ef388629e0520783b4af`; tracked tree clean; only protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` present (not read or modified). Starting reference state matches the task baseline.

Files changed by this task: this new report; a correction notice at the top of `analysis/212-task212-r1-correction-exact-version-conntrack-verification.md`; a correction notice at the top of `analysis/212-task212-r2-d28-termination-mechanism-evaluation.md`; and the Task212-R2-Correction status in `ROADMAP.md`. No other file was changed. `analysis/00-README.md` is not updated because its current convention indexes older task statuses and does not index the recent Phase 6 report statuses (Task 208/211 reports are absent); `ROADMAP.md` carries the current task status.

### 2.2 Exact versions and provenance

| Item | Value | Verification |
|---|---|---|
| Target OS | OpenWrt 25.12.6 | Task baseline; OpenWrt core `v25.12.6` commit `64900e756efa667774214f9c6b17c113222e01f7` (R1 baseline) |
| Kernel | Linux 6.12.112 | `target/linux/generic/kernel-6.12` declaration; archive SHA-256 `164dc9d1f6c93c61a15e1f071c48379b467f2b17c469cce7223471968208ed03` re-checked with `sha256sum` |
| conntrack-tools | 1.4.8, OpenWrt package 1.4.8-r1 | archive SHA-256 `067677f4c5f6564819e78ed3a9d4a8980935ea9273f3abb22a420ea30ab5ded6` re-checked; package directory contains only `Makefile` and `files/conntrackd.init`, no patches |
| libnetfilter_conntrack | 1.1.0, OpenWrt package 1.1.0-r1 | archive SHA-256 `67edcb4eb826c2f8dc98af08dabff68f3b3d0fe6fb7d9d0ac1ee7ecce0fe694e` re-checked; OpenWrt package directory contains only `Makefile`, no patches |
| libmnl | 1.0.5 (OpenWrt recipe) | OpenWrt recipe `PKG_VERSION:=1.0.5`, hash `274b9b919ef3152bfb3da3a13c950dd60d6e2bcd54230ffeca298d03b40d0525` matched by `sha256sum`; one build patch `001-fix_build.patch` |
| Xray | `XTLS/Xray-core` tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` | `git ls-remote` tag equals commit; GitHub API confirms commit; shallow clone at the tag verified HEAD |
| Tachyon | `Dushnilin/tachyon` commit `5bb89ae33a17d46133badf2c01566e8eb0a32652` | GitHub API confirms commit (date 2026-12-25T14:48:58Z); files read from raw at that commit |
| OpenWrt generic kernel patches | No patch changes `ctnetlink_del_conntrack`, `nf_conntrack_find_get`, `nf_ct_get_id` or `CTA_ID` validation | Search of `target/linux/generic` found only `pending-6.12/600-netfilter_conntrack_flush.patch`, which adds a `/proc` flush-by-address path (revalidated) |

The Tachyon repository is used only as a comparative reference, not as an approved requirement or design source. Mihomo/Clash and sing-box remain permanently excluded from the product by D-41.

### 2.3 Evidence sources for current VPN Manager behavior

Source files inspected at the starting commit: `cmd/vpnmand/main.go`, `cmd/vpnmand/startup_component.go`, `cmd/vpnmand/policy_integration.go`, `internal/api/devices.go`, `internal/api/features.go`, `internal/api/runtime.go`, `internal/devices/manager.go`, `internal/devices/model.go`, `internal/policy/policy.go`, `internal/policy/coordinator.go`, `internal/xray/compiler.go`, `internal/xray/invariants.go`, `internal/txn/txn.go`, `internal/ubus/registry.go`. Normative input read: `AGENTS.md`, `analysis/00-README.md`, `ROADMAP.md` Phase 6, `analysis/10` §§7.1–7.3 and 16.4–16.7, `analysis/11` §§3, 3.1, 7, 11, `analysis/12` §§3.6, 3.8, 6, `analysis/14` D-28, `analysis/17` REQ-204/212/213/214, `analysis/20`, `analysis/21` TV-05, `analysis/23` scenarios 267/272, `analysis/52`, and `analysis/211` M-05 definition.

## 3. Audit finding disposition (M-01 – M-04)

### 3.1 M-01 — Endpoint-level termination versus conntrack-entry termination

- **Disposition:** normative misinterpretation in Task212-R2; corrected.
- **R2 statements superseded:** executive summary ("TR2 ... does not solve ... client-visible TCP/UDP/QUIC termination"; "UDP and QUIC cannot be 'terminated' by conntrack deletion"); §4.1/§4.2 "client-visible termination NOT GUARANTEED"; §6 (all three subsections used as failure conditions); §11.2 ("proven client-visible termination method for TCP, UDP and QUIC"); §12 item 1.
- **Exact normative sources:** D-28 (`analysis/14` §1.13) and REQ-204 (`analysis/17`). Neither mentions RST, FIN or QUIC `CONNECTION_CLOSE`. `analysis/10` §16.6 states: "Policy changes apply immediately. Transaction/Policy Manager terminates only conntrack entries matching the affected MAC/flow set using the exact-filter `conntrack` utility (1.4.8-r1, not default-installed), never a global flush; unrelated devices remain connected. If exact identification cannot be proven safe, the operation is refused." `analysis/11` §3.1 item 8 states: "On a policy change, Transaction/Policy Manager computes the affected MAC/tuple set and terminates only matching existing conntrack entries through the approved exact-filter mechanism (`conntrack` 1.4.8-r1, not a global flush); unrelated devices remain connected. If the exact affected-flow mechanism cannot be proven safe on target, the operation is refused rather than guessed (`D-28`, `TV-05`)."
- **Correct interpretation.** The object to terminate under the approved architecture is the affected existing conntrack entries. Deleting a conntrack entry is a kernel state removal. It is distinct from: (a) closing an application-level proxy session (for example, a Tachyon/Clash session or an Xray outbound session); (b) closing an Xray process socket; (c) forcing a client-visible TCP or UDP failure; and (d) sending TCP RST/FIN or QUIC `CONNECTION_CLOSE`. D-28 does not require (a)–(d). The Russian UI warning says "Текущие соединения устройства могут быть разорваны" ("current connections of the device may be broken"), which is permissive.
- **Factual part retained.** It remains SOURCE-VERIFIED that Linux `nf_ct_delete()` sends no TCP RST/FIN and touches no endpoint socket, that UDP has no L4 teardown signal, and that QUIC/Hysteria2 run over UDP and may survive via NAT rebinding/path validation. These facts describe what conntrack deletion does not do; they are not, by themselves, a D-28 failure. If the owner separately wants client-visible closure, that is a new requirement requiring an explicit owner decision; this report does not invent it.
- **Impact on R2 conclusion.** R2's negative conclusion is narrowed: endpoint teardown is not a rejection criterion. The remaining open questions are exact affected-device/flow identification, identity preservation across the dump-to-delete race, failure/refusal semantics, and whether probabilistic identity is acceptable. D-28 is not weakened by this correction.

### 3.2 M-02 — Refusal of the whole policy mutation when safe termination cannot be guaranteed

- **Disposition:** failure-semantics error in Task212-R2; corrected.
- **R2 statements superseded:** executive summary ("apply the new policy where the accepted architecture already permits it, refuse exact connection termination ..."); §4.6 Candidate F ("apply the new policy where safe, but refuse exact connection termination ..."); §8 failure matrix row "Policy update succeeds, termination fails — must report mismatch"; §11.1 item 4/5; §12 item 7 framing refusal of termination only.
- **Exact normative sources.** D-28: policy changes apply immediately; only affected existing connections are terminated; no global flush; unrelated devices not affected. REQ-204: "exact affected MAC/tuple identification and termination mechanism verified (`conntrack` exact filters); ... refuse if exact safe termination cannot be guaranteed." `analysis/11` §3.1 item 8: "If the exact affected-flow mechanism cannot be proven safe on target, the operation is refused rather than guessed." The task wording is explicit: "If exact safe identification and termination cannot be guaranteed, refuse the policy mutation as a whole."
- **Correct rule.** If exact safe identification and termination cannot be guaranteed, the policy mutation is refused before any persistent or effective change: no new desired state is persisted, no new effective policy is applied, and no conntrack entry is deleted. Applying/persisting a new policy and then reporting "termination failed" is a partial operation; it does not satisfy D-28 and is not permitted as a D-28 success path. Desired-state persistence, effective-policy application, irreversible conntrack deletion and transaction commit are four distinct steps and must not be collapsed.
- **Rollback problem.** Policy configuration is mostly reversible (nftables table, `ip rule`, route can be removed/restored). Conntrack deletion is irreversible: a deleted entry, its NAT binding and the associated client session cannot be restored by rolling back policy configuration. An endpoint RST (if some future approved mechanism used one) is likewise irreversible. Therefore a design must not rely on rollback to undo termination, and failure after one or more deletions must be represented honestly as irreversible partial completion, not as a successful rollback. This report does not design the Transaction Manager; it records the constraint and the currently unimplemented state.
- **Current code alignment.** There is no termination step at all in current production code, so the current system neither applies-then-fails nor refuses the mutation for D-28 reasons; it simply does not perform affected-connection termination (Task 205 M-05, re-confirmed by production grep: no `conntrack` references in `internal` or `cmd` non-test Go files).

### 3.3 M-03 — Exact conntrack-tools 1.4.8 ENOENT behavior

- **Disposition:** exact-version source conflict resolved; one R1 output detail corrected.
- **R1 statements checked.** R1 §3.2 and §8.2 correctly state that `ENOENT` is ignored/treated as vanished and that other errors abort; R1 §7.5/§8.2 additionally said the callback "still prints the entry". That last detail is wrong: on `ENOENT` the callback jumps to `done` before formatting `buf`, so it prints an uninitialized stack buffer (`char buf[1024]`, never written on that path). It still increments `counter` and returns `MNL_CB_OK`. The correction notice in R1 records this.
- **Exact trace and case table:** see §4. The conflict is resolved as follows: per-entry `ENOENT` is **suppressed** in conntrack-tools 1.4.8; the command exits **0** if no other error occurs; a different delete error terminates the process with a non-zero status after possibly deleting earlier entries; dump errors (including `NLM_F_DUMP_INTR` → `EINTR`) terminate with failure after possibly deleting earlier entries. `--id` is a userspace dump filter only and does not make the kernel delete identity-preserving.

### 3.4 M-04 — Correction of imprecise TCP timeout statements

- **Disposition:** imprecise technical statement in Task212-R2 §6.1; corrected from exact Linux 6.12.112 documentation and source.
- **R2 statement.** "If deletion occurs and later packets are blocked, the client retransmits. Default `tcp_retries2` is 15, corresponding to roughly 13–30 minutes before failure."
- **Exact Linux 6.12.112 source.** `include/net/tcp.h:105` defines `#define TCP_RETR2 15`. `Documentation/networking/ip-sysctl.rst:697-713` states that, for `tcp_retries2`, a hypothetical connection with exponential backoff and initial RTO `TCP_RTO_MIN` retransmits N times before killing the connection at the (N+1)th RTO; "The default value of 15 yields a hypothetical timeout of 924.6 seconds and is a lower bound for the effective timeout. TCP will effectively time out at the first RTO which exceeds the hypothetical timeout." 924.6 s is about 15.4 minutes; the effective timeout can be longer and depends on the endpoint's measured RTO and packet-loss pattern.
- **Additional corrections.** (1) Conntrack deletion does not start that endpoint timer and does not block packets by itself; it removes router tracking state. Whether the client times out depends on what happens to its packets afterwards (forwarded, blocked, dropped, NAT-rebound). (2) Linux 6.12.112 initializes `tn->tcp_loose = 1` (`net/netfilter/nf_conntrack_proto_tcp.c:1638`), so `nf_conntrack_tcp_loose` is enabled by default in this version; a later packet can create a new conntrack entry. (3) If packets continue to traverse under the new policy without being blocked, no failure need occur at all. The statement must not be used as a precise termination bound.

## 4. Exact conntrack-tools / Linux source trace

All paths are from the exact archives verified in §2.2. Line numbers are from those archives.

### 4.1 Dump request and callback

`src/conntrack.c:3348-3375` (case `CT_DELETE`) initializes filters, creates a dump filter (L3 family, optional mark), and calls:

```c
res = nfct_mnl_dump(sock, NFNL_SUBSYS_CTNETLINK,
                    IPCTNL_MSG_CT_GET, mnl_nfct_delete_cb,
                    cmd, filter_dump);
```

`nfct_mnl_dump` (`src/conntrack.c:2451-2465`) builds a `GET` request with `NLM_F_DUMP` and calls `__nfct_mnl_dump`. `__nfct_mnl_dump` (`2427-2449`) sends the request, then loops `mnl_socket_recvfrom` → `mnl_cb_run(buf, res, seq, portid, cb, data)`. A callback return `<= MNL_CB_STOP` breaks the loop; the function returns the last `res`.

`mnl_nfct_delete_cb` (`src/conntrack.c:1970-2022`) for each dumped entry:

1. `ct = nfct_new()`; `nfct_nlmsg_parse(nlh, ct)` parses the dumped record.
2. `nfct_filter(cmd, ct, cur_tmpl)` applies userspace filters; excluded entries go to `destroy_ok` with no output or deletion.
3. Calls `nfct_mnl_request(modifier_sock, NFNL_SUBSYS_CTNETLINK, nfct_get_attr_u8(ct, ATTR_ORIG_L3PROTO), IPCTNL_MSG_CT_DELETE, NLM_F_ACK, NULL, ct, NULL)`.
4. If `res < 0`: if `errno == ENOENT`, `goto done` (suppressed); otherwise `exit_error(OTHER_PROBLEM, "Operation failed: %s", err2str(errno, CT_DELETE))`.
5. Otherwise formats output (unless `done` was reached), prints `buf`, increments `counter`, destroys `ct`, returns `MNL_CB_OK`.

`exit_error` (`src/conntrack.c:925-941`) prints to stderr and calls `exit(status)`; `OTHER_PROBLEM` is non-zero. `do_command_ct` (`3225-3616`) treats a negative `res` from the dump by calling `exit_error` (`3607-3609`) and otherwise returns `EXIT_SUCCESS` (`3615`). `main` returns `res < 0 ? EXIT_FAILURE : EXIT_SUCCESS` (`3856`).

### 4.2 Parsing of the dumped record and delete-request construction

libnetfilter_conntrack 1.1.0:

- `src/conntrack/parse_mnl.c:888-891` validates `CTA_ID` as `u32`; `996-999` stores it:
  `ct->id = ntohl(mnl_attr_get_u32(tb[CTA_ID])); set_bit(ATTR_ID, ct->head.set);`
- `src/conntrack/build_mnl.c:453-595` (`nfct_nlmsg_build`) emits `CTA_TUPLE_ORIG`, `CTA_TUPLE_REPLY`, `CTA_ZONE` when their attribute bits are set (lines 422, 475, 502), plus status/timeout/mark/counters/helper/labels/NAT/sequence/synproxy attributes from the parsed object. A search for `CTA_ID` in `build_mnl.c` returns no match; the file has no code that emits `CTA_ID`. Thus the object parsed from the dump contains `ATTR_ID`, but the delete request built from it does not carry `CTA_ID`.
- `src/conntrack.c:2485-2500` (`nfct_mnl_request`) builds the header with `nfct_mnl_nlmsghdr_put`, calls `nfct_nlmsg_build(nlh, ct)`, then `nfct_mnl_talk`.
- `nfct_mnl_talk` (`src/conntrack.c:2467-2483`) sends the request, receives one message, and returns `mnl_cb_run(buf, ret, seq, portid, cb, data)` with `cb = NULL`.

Kernel dump includes the ID: Linux 6.12.112 `net/netfilter/nf_conntrack_netlink.c:512-522` (`ctnetlink_dump_id`, `nla_put_be32(skb, CTA_ID, (__force __be32)nf_ct_get_id(ct))`) is called by `ctnetlink_dump_info` (`552-560`).

### 4.3 Netlink ACK handling and libmnl iteration/propagation

Linux 6.12.112 `net/netfilter/nf_conntrack_netlink.c:1590-1641` (`ctnetlink_del_conntrack`):

1. Parses `CTA_ZONE` (1601). If `CTA_TUPLE_ORIG` and not `CTA_FILTER`, parses original tuple (1605-1607); else reply tuple (1608-1610); else treats as flush (1611-1617).
2. `h = nf_conntrack_find_get(net, &zone, &tuple)`; if none, `return -ENOENT` (1622-1624).
3. If `cda[CTA_ID]` is present, compares `nla_get_be32(cda[CTA_ID])` to `(__force __be32)nf_ct_get_id(ct)`; on mismatch, `nf_ct_put` and `return -ENOENT` (1628-1635).
4. Calls `nf_ct_delete(ct, ...)`, puts the reference, returns 0 (1637-1640).

libmnl 1.0.5 `src/callback.c`:

- `mnl_cb_error` (`19-34`): reads `struct nlmsgerr`; sets `errno` from `-err->error` (or `err->error`); returns `MNL_CB_STOP` (0) when `err->error == 0` (success ACK) and `MNL_CB_ERROR` (-1) when non-zero.
- `__mnl_cb_run` (`48-97`): for `NLMSG_ERROR`, calls the default control callback; if return `<= MNL_CB_STOP`, leaves the loop. Before that it rejects portid mismatch (`ESRCH`), sequence mismatch (`EPROTO`), and `NLM_F_DUMP_INTR` (`EINTR`), returning -1.
- Therefore a successful delete ACK yields `res = 0`; a kernel `-ENOENT` error ACK yields `res = -1` with `errno = ENOENT`; any other kernel error yields `res = -1` with the corresponding `errno`.

`__nfct_mnl_dump` breaks with the negative `res`, and `do_command_ct` exits with failure. On the dump path, a `mnl_cb_run` returning `MNL_CB_ERROR` propagates negative `res`.

### 4.4 Callback return values, exit status and user-visible output

- In `mnl_nfct_delete_cb`, every path returns `MNL_CB_OK` except `exit_error` (which exits the process) and allocation failure (`ct == NULL` returns `MNL_CB_OK` silently). The callback never returns `MNL_CB_ERROR`.
- Per-entry outcomes:
  - successful delete: `res == 0`; prints formatted entry; `counter++`; continues.
  - `ENOENT`: `goto done`; prints uninitialized `buf` (undefined output; `buf` is declared at 1977 and no formatting call occurs on this path); `counter++`; continues; no error status.
  - other kernel error: `exit_error(OTHER_PROBLEM, ...)`; prints error to stderr; exits non-zero.
  - userspace filter exclusion: `goto destroy_ok`; no print, no counter, no delete.
- Exit status of `conntrack -D`: `EXIT_SUCCESS` (0) when the dump completes and every processed entry either succeeded or returned `ENOENT`; `EXIT_FAILURE` (non-zero) when a non-`ENOENT` delete error or a dump/iteration error occurs. The exit status cannot distinguish "all matched entries deleted", "all matched entries had vanished", "no entry matched", or "replacement entry matched by tuple was deleted".

### 4.5 Required case analysis

| Case | Kernel result | conntrack 1.4.8 behavior | Exit status / output |
|---|---|---|---|
| Original entry vanished before delete; no replacement | `-ENOENT` from `nf_conntrack_find_get` | `errno == ENOENT` → `goto done`; no delete; `counter++` | Exit 0 (unless later error); prints uninitialized buffer |
| Same tuple and zone reused by a replacement entry | `nf_conntrack_find_get` finds replacement; request has no `CTA_ID`, so no ID check; `nf_ct_delete(replacement)` returns 0 | Treated as normal success; `counter++` | Exit 0; prints replacement entry; replacement was deleted; indistinguishable from deleting the original |
| Optional identity attribute present and mismatching (only possible with a custom sender; native CLI never sends `CTA_ID`) | Lookup finds current entry; `CTA_ID` differs → `nf_ct_put`, `return -ENOENT`; no delete | If a similar custom client treated it like 1.4.8 native CLI, `ENOENT` would be suppressed; native CLI cannot send `CTA_ID` at all | For native CLI this case does not occur; a custom client controls its own reporting and can distinguish its own request's ID |
| Another deletion error after earlier entries were deleted | Error ACK for the failing entry | Earlier entries already deleted; `exit_error` terminates immediately; remaining dump entries not processed | Non-zero exit; partial irreversible deletion; no rollback |
| Dump interrupted or receive/parse error after earlier deletions | Dump error (`NLM_F_DUMP_INTR` → libmnl `EINTR`, or receive error) | Earlier callbacks already completed deletions; `__nfct_mnl_dump` returns negative; `do_command_ct` `exit_error` | Non-zero exit; partial deletion; no proof of full enumeration |
| Userspace filter excludes entry | No delete request | No output, no counter, no delete | Unchanged |

### 4.6 Partial-delete implications

- Deletion is sequential per dump entry; there is no kernel transaction across the dump. A later non-`ENOENT` error or a dump error leaves earlier deletions irreversibly applied.
- `ENOENT` does not cause failure; a same-tuple replacement is deleted silently and reported as success because the native request omits `CTA_ID`.
- Because the `ENOENT` path prints an uninitialized buffer and increments `counter`, the printed line count and content on that path are not reliable evidence of what happened. A caller must not use the native CLI's output or exit status to prove that exact intended entries were deleted or that no replacement was deleted.
- `--id`/`-i` maps to `ATTR_ID` (`src/conntrack.c:458`) and is used by `nfct_filter`/`nfct_cmp` in userspace to select which dumped entries match. It does not alter `nfct_nlmsg_build`, so it does not add `CTA_ID` to the delete request and does not close the replacement race.

## 5. CTA_ID identity and race analysis

### 5.1 Source-proven facts

- **Parsed in userspace:** libnetfilter_conntrack 1.1.0 `parse_mnl.c:996-999` stores `CTA_ID` in `ct->id` (host order via `ntohl`). **Not emitted:** `build_mnl.c` has no `CTA_ID` emission; native `conntrack -D` therefore sends no `CTA_ID`.
- **Dump exposes ID:** Linux 6.12.112 `ctnetlink_dump_id` (`nf_conntrack_netlink.c:512-522`) emits `CTA_ID` as `__be32` of `nf_ct_get_id(ct)` in every dumped entry (`ctnetlink_dump_info`, `552-560`).
- **Delete validates only if present:** `ctnetlink_del_conntrack` (`1588-1641`) checks `cda[CTA_ID]` at `1628-1635` after `nf_conntrack_find_get`; mismatch returns `-ENOENT` without deletion; match proceeds to `nf_ct_delete`. A raw ctnetlink client can include `CTA_ID`; it must send network-order bytes matching `nla_get_be32` (the dump value; libnetfilter's `ntohl` conversion means a client reusing parsed `ct->id` would need `htonl`; INFERRED from the two source lines).
- **ID construction:** `nf_ct_get_id` (`net/netfilter/nf_conntrack_core.c:474-506`) returns `u32` from a siphash of four inputs: `(unsigned long)ct`, `(unsigned long)ct->master`, `(unsigned long)nf_ct_net(ct)`, and `siphash(&ct->tuplehash[IP_CT_DIR_ORIGINAL].tuple, ...)`. The seed is initialized once with `net_get_random_once`. The kernel comment calls it "an almost-unique pseudo-id". Zone is not an input. There is no monotonic counter or generation number.
- **Lookup key and lifetime:** `nf_conntrack_find_get` (`817-841`) searches hash buckets by tuple/zone/net and takes a reference; `nf_ct_key_equal` (`699-714`) checks tuple, zone, confirmed state and same net namespace, not `nf_ct_get_id`. `nf_ct_delete` (`658-696`) sets `IPS_DYING_BIT`, reports `IPCT_DESTROY`, removes lists and drops the reference; it sends no RST/FIN and does not close sockets.

### 5.2 Guarantees, probabilities and residual races

| Property | Assessment | Basis |
|---|---|---|
| Same entry seen in dump and later deleted: ID stable across its lifetime | Source-verified for the documented inputs (address, master, netns, original tuple do not change while the object lives) | `nf_conntrack_core.c:479-505` |
| ID globally unique | No. 32-bit hash output; kernel says "almost-unique" | `478-506` |
| ID distinguishes a replacement entry with same tuple/zone | Usually yes: a different `nf_conn` at a different address gives a different hash input; ID compare returns `ENOENT` and protects the replacement | `nf_conntrack_netlink.c:1622-1635`; `nf_conntrack_core.c:474-506` |
| ID absolutely prevents replacement deletion | No. Collision in the 32-bit output is possible; a replacement that reuses the same `nf_conn` address with the same master/null, net namespace and original tuple produces identical hash inputs; zone is not hashed. This is probabilistic protection, not a generation guarantee | Same source |
| Residual race between enumeration and deletion | Yes. Dump and delete are separate kernel operations; between them the original entry can vanish and a replacement with the same tuple/zone can appear. With `CTA_ID` compare-and-delete, the replacement is normally rejected; without `CTA_ID`, it is deleted | `ctnetlink_del_conntrack`; `nf_conntrack_find_get` |
| Concurrent deletion between lookup and compare/delete | The reference keeps the object alive; `nf_ct_delete` returns false if `IPS_DYING` was already set. `ctnetlink_del_conntrack` does not propagate that `false` as an error; it still returns 0. No replacement is deleted by this path because the held reference is to the looked-up object | `nf_conntrack_core.c:658-696`; `nf_conntrack_netlink.c:1637-1640` (INFERRED from control flow) |
| Atomic dump+delete or atomic all-or-nothing termination | Not provided by kernel or native CLI; per-entry operations | §4 |
| On-target behavior | UNVERIFIED; no host/namespace or AX3000T test performed | — |

Conclusion: the mechanism is not impossible. Tuple+zone+`CTA_ID` gives a meaningful compare-and-delete guard that rejects most replacement deletions. It is not a mathematically unique identity and cannot be called strict. The practical limit must be stated openly: it dramatically reduces, but does not eliminate, replacement deletion; native CLI does not use it; and dump/delete remains non-atomic with irreversible partial effects.

## 6. Tachyon source trace and limitations

Pinned snapshot: `Dushnilin/tachyon` commit `5bb89ae33a17d46133badf2c01566e8eb0a32652`. Files inspected: `src/routing_profiles.rs`, `src/api.rs`, `src/core_mgr.rs`, `src/ubus_bridge.rs` (line numbers from that snapshot).

### 6.1 How Tachyon updates routing and selects a connection-closing mode

`apply_routing_profile` (`routing_profiles.rs:970-1122`):

1. Computes previous/next active profile, mode, effective strategy and default tunnel section under the data write lock; updates in-memory settings (`active_routing_profile`, `routing_profile_mode`, `clash_mode`) and computes `kick_mode`, `affected_tags`, `changed`, `mode_changed` (`991-1031`). `kick_mode` is `"all"` when strategy or default tunnel section changed; otherwise `find_kick_mode_for_slug` reads the profile's `kick_connections` value and accepts only `"all"` or `"none"`, defaulting to `"affected"` (`878-895`).
2. `collect_affected_outbound_tags` (`897-921`) iterates all *enabled* store sections that have `mode_overrides` or `clash_modes`, and inserts outbound tag names: `sel-<id>`, `<id>-out`, `<id>`, plus targets from overrides (`sel-<target>`, `<target>-out`, `<target>`, and `target_outbound`). This is a global tag set derived from the current store; it is not a per-device old/new effective-policy delta and is not a tuple or MAC set.
3. `needs_deep_reload = prev_strategy != next_strategy || prev_default_sec != next_default_sec` (`1034`).
4. **State is updated before the core operation.** If `changed || mode_changed`, it calls `core.state.save()` and syncs ubus/store JSON/cache (`1062-1066`).
5. Tier selection (`1068-1077`): `deep_reload` if `needs_deep_reload` → `core.apply_or_reload().await?` then `set_clash_mode` (errors from `set_clash_mode` ignored); `instant_mode` if only `changed` → `core.set_clash_mode(&target).await?`; else `noop`.
6. Only if `changed`, it calls `kick_stale_connections(core, &kick_mode, &affected_tags).await` (`1079-1080`), then syncs network state and records runtime timestamps. If deep reload or `set_clash_mode` failed, `?` returns early after state was already persisted; `kick_stale_connections` is not called and the caller sees an error.

### 6.2 How connections are obtained, identified, matched and deleted

`kick_stale_connections` (`routing_profiles.rs:923-968`):

- Returns immediately if `kick_mode == "none"` or `core_running` is false (`928-934`).
- `"all"`: sends `DELETE /connections` to the core Clash-compatible API and ignores the result (`let _ =`), then returns (`935-938`). This closes all core sessions.
- `"affected"` (and any value other than `none`/`all` normalized to it):
  1. `GET /connections` via `core.clash_request`. If the request fails or the response has no `connections` array, the function returns silently (`940-945`).
  2. Iterates returned connections. The identifier is the JSON `"id"` string (`951-953`). Each connection's `"chains"` array matches if any chain string equals an affected tag or *starts with* an affected tag (`affected_tags.contains(c) || affected_tags.iter().any(|t| c.starts_with(t))`, `954-961`).
  3. **Empty set matches all:** condition is `if chains_match || affected_tags.is_empty()` (`962`). When the collected tag set is empty, every connection is selected.
  4. **256-connection limit:** `if closed >= 256 { break; }` at the top of the loop (`948-950`). The local `closed` counter increments after issuing a `DELETE` request, regardless of success (`963-965`). There is no truncation flag, warning or continuation.
  5. **Delete errors are ignored per connection:** `let _ = core.clash_request("DELETE", &path, None).await;` (`964`). The function returns `()`, so no caller-visible success/failure counts exist. A failed delete still consumes one of the 256 slots.
- Connection fields used for matching are only `id` and `chains` (outbound tag chain). Source IP, destination tuple, MAC and device identity are not used in `kick_stale_connections`.
- The separate manual filtered API `/api/core/connections/close-filtered` (`api.rs:1826-1962`) accepts `client_ip`, `host`, `outbound`, `section`, optional `dry_run`; requires at least one filter; reads `GET /connections`, filters with `matches_connection_filter` (`api.rs:9777+`), validates the ID with `is_safe_clash_connection_id`, optionally samples up to 15, then deletes each matched ID via `DELETE /connections/{id}`. It counts `closed`/`failed` and returns `ok: true` even when `failed > 0`. This API is not used by `apply_routing_profile`. Other API entries `POST /api/core/connections/close` and ubus `close_connection`/`close_all_connections` (`api.rs:1809-1825`; `ubus_bridge.rs:8945-8957`) also ignore delete errors and can close all connections when the ID is empty or for `close_all_connections`.

### 6.3 Reload versus cold restart

`apply_or_reload` (`core_mgr.rs:4271+`) calls `apply_or_reload_inner` (`4019-4269`). The inner path plans a core reload; if the plan requires restart (`4183-4190`), or hot-reload preflight is unreachable (`4198-4202`), or the core rejects hot reload (`4213-4217`), or the config digest is unchanged after hot reload (`4237-4250`), it drops the reload lock and calls `self.start_boxed()` — a cold restart that stops the old core and starts a new process with a fresh PID (`start_inner`, `3102-3116`; `restart` at `3090-3093` documents "Cold-restart ... stopping the running process (fresh PID)"). `restart()` itself is `start_boxed()`. `apply_or_reload` also auto-rolls back to the last working config under observation when validation/startup fails (`4273-4295`). Therefore a "deep reload" can cold-restart tachyon-core and terminate all core sessions, not only affected ones.

### 6.4 What is and is not transferable

**Core-session versus Linux conntrack.** Tachyon's `kick_stale_connections` and the filtered API call the core's Clash-compatible `/connections` API. They act on application-level proxy sessions tracked by tachyon-core. No code in this path deletes Linux conntrack entries. Tachyon separately reads Linux conntrack for its connections/diagnostics view (`ubus_bridge.rs:8236+`, `read_pure_rust_conntrack_connections_with_infra`, `parse_conntrack_connections_text`), but that is read-only display and is not used for `close_connection`/`kick_stale_connections`. Deleting a core session is not evidence of deleting the corresponding Linux conntrack entry, and vice versa.

**Does Tachyon satisfy D-28?** No, not from this source:

- Affected-device identity is absent; matching is by global outbound tag chain, not by MAC or exact affected tuple.
- `affected_tags.is_empty()` closes all connections; `"all"` closes all; the 256 cap silently truncates; per-connection errors are ignored; failure of list/delete is silent.
- Applying `"all"` or an empty tag set affects unrelated devices, violating D-28's unrelated-device condition.
- Deep reload can cold-restart the core, affecting all devices and listeners.
- It closes core sessions, not Linux conntrack entries; the D-28 architecture object is the conntrack entry.
- State is persisted before core apply; failure leaves persisted desired state ahead of effective state with no transaction/commit semantics.

**Transferable concepts (comparative only, not approved design):**

- A management API that exposes active sessions with stable IDs and supports per-session close is useful in principle; Xray v26.11.9 does not provide one.
- The manual filtered endpoint's explicit `dry_run`, match count, and separate `closed`/`failed` counts illustrate the kind of honest result reporting a design should require — but its `ok: true` with failures and the ignored-error paths must not be copied.
- Explicit mode selection (`none`/`affected`/`all`) shows why "all" must remain excluded by D-28 and why an empty affected set must be treated as "nothing to terminate", never "everything".

**Not transferable:** Tachyon's Clash API, Clash/Mihomo compatibility (permanently excluded by D-41), outbound-tag matching as device/flow attribution, tag prefix matching, silent truncation, ignored errors, empty-set-equals-all behavior, all-mode closure, cold-restart fallback as a per-device solution, and treating core-session closure as conntrack deletion. Tachyon is not a source of approved VPN Manager requirements.

## 7. Xray v26.11.9 API capability analysis

Pinned source: `XTLS/Xray-core` tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` (tag-to-commit verified by `git ls-remote`; shallow clone at the tag verified commit).

### 7.1 Registered API services and methods

`infra/conf/api.go:16-49` maps `api.services` strings to service configs: `reflectionservice`, `handlerservice`, `loggerservice`, `statsservice`, `observatoryservice`, `routingservice`. `app/commander/commander.go` creates each listed service object and calls its `Register(server)` on the gRPC server (`Start`, lines 48-65 for creation, 80-92 for registration). The complete set of gRPC service registrations in `app/**` (non-test) is: `LoggerService`, `ObservatoryService`, `HandlerService`, `RoutingService`, `StatsService`. No service for active connections exists.

| Service | Methods (exact proto) | Active-connection capability |
|---|---|---|
| `HandlerService` (`app/proxyman/command/command.proto`) | `AddInbound`, `RemoveInbound`, `AlterInbound`, `ListInbounds`, `GetInboundUsers`, `GetInboundUsersCount`, `AddOutbound`, `RemoveOutbound`, `AlterOutbound`, `ListOutbounds` | Inbound/outbound configuration and user management only; no connection list, no connection ID, no close. `AlterInbound` applies typed operations (`AddUserOperation`/`RemoveUserOperation`); no connection operation exists |
| `StatsService` (`app/stats/command/command.proto`) | `GetStats`, `GetStatsOnline`, `QueryStats`, `GetSysStats`, `GetStatsOnlineIpList`, `GetAllOnlineUsers`, `GetUsersStats` | Aggregate counters and per-user online IP maps (`GetStatsOnlineIpList` returns `map<string,int64>` of IP→last seen; `GetUsersStats` returns user email, IP list, traffic). No per-connection handle, tuple inventory or close API (`command.go:63-162`) |
| `ObservatoryService` (`app/observatory/command/command.proto`) | `GetOutboundStatus` | Probe results per outbound; no connection data or close |
| `RoutingService` (`app/router/command/command.proto`) | `SubscribeRoutingStats`, `TestRoute`, `GetBalancerInfo`, `OverrideBalancerTarget`, `AddRule`, `RemoveRule`, `ListRule` | Routing decisions, balancer override and rules; no connection enumeration/handle/close (§7.2) |

### 7.2 `RoutingService.SubscribeRoutingStats` assessment

`RoutingContext` fields (`app/router/command/command.proto:17-31`): `InboundTag`, `Network`, `SourceIPs[]`, `TargetIPs[]`, `SourcePort`, `TargetPort`, `TargetDomain`, `Protocol`, `User`, `Attributes`, `OutboundGroupTags[]`, `OutboundTag`, `LocalIPs[]`, `LocalPort`, `VlessRoute`. There is no connection ID, session handle, state, byte count, or close token.

`routingServer` holds `routingStats stats.Channel` (`app/router/command/command.go:15-19`). `SubscribeRoutingStats` (`107-135`): if `s.routingStats == nil`, returns `errors.New("Routing statistics not enabled.")`; otherwise subscribes to the stats channel and streams each published `routing.Route` converted to `RoutingContext` until the client context ends or the channel closes. It is a subscription to published routing events, not an inventory snapshot; it has no completion marker and no replay guarantee (INFERRED from the implementation). There is no method in the service that accepts a routing event or ID to close a connection.

Critically, the registered service in v26.11.9 is constructed with a nil channel:

```go
// app/router/command/command.go:143-152
func (s *service) Register(server *grpc.Server) {
    common.Must(s.v.RequireFeatures(func(router routing.Router, stats stats.Manager) {
        rs := NewRoutingServer(router, nil)
        RegisterRoutingServiceServer(server, rs)
        ...
```

So `SubscribeRoutingStats` on a normally configured Xray returns "Routing statistics not enabled." `TestRoute` also checks `s.routingStats != nil` before publishing (`100-103`). A repository-wide search for `NewRoutingServer` finds the nil registration plus unit-test constructors only; no production path sets a routing-stats channel for the registered service. Even if one existed, the stream exposes no closable handle.

Conclusion: **Xray v26.11.9 exposes no supported active-connection enumeration, no stable per-connection identifier, no per-connection or filtered close, and no supported way to map a routing event to a live closable session.** `TestRoute` only evaluates a synthetic routing context. `GetBalancerInfo`/`OverrideBalancerTarget` change only the balancer override and do not move or close existing connections. Source IP and outbound information cannot safely identify one live session: multiple concurrent sessions can share source IP and outbound tag, and no close call exists. Adding a custom Xray fork, patch or new API is prohibited by D-15 and by this task's scope.

### 7.3 Current VPN Manager Xray Manager baseline

`internal/xray/compiler.go:31,114` defines only `ObservatoryService` and sets `APIConfig.Services` to exactly `[ObservatoryService]`; `internal/xray/invariants.go:242-244` rejects any other service list. No production Go code references `RoutingService`, `GetBalancerInfo`, `OverrideBalancerTarget`, or `SubscribeRoutingStats` (grep of `internal` and `cmd` excluding tests is empty). Xray Manager currently observes outbounds through `ObservatoryService/GetOutboundStatus` (`internal/xray/observatory.go:122`) and owns process/listener lifecycle. Thus D-34's approved `RoutingService` boundary is not yet wired into the current generated configuration; this is a baseline implementation gap to record for the owner, not a change made here. Normative documents were not modified.

Xray application-session closure, even if an API existed, would close Xray outbound/proxy sessions; it would not equal Linux conntrack entry deletion. The two mechanisms manage different state and must not be conflated.

## 8. Complete VPN Manager mutation-path analysis

### 8.1 Current path for a device-mode mutation

1. **API/ubus entry.** `vpnmanager.devices` exposes `list`, `rename`, `set_mode`, `delete` (`internal/ubus/registry.go:208+`; `internal/api/devices.go:16, 96-113`). `set_mode` accepts `{mac, mode}`, required strings; unknown/missing/wrong-type arguments are rejected (`devicesCall`). ACL requires control permission for `set_mode` (`analysis/12` §6).
2. **Device Manager mutation.** `devices.Manager.SetMode` (`internal/devices/manager.go:207-235`): validates MAC and mode (`follow`/`always_direct`), takes the manager mutex, loads `devices.json`, denies unknown MAC, compares old mode (same mode is a successful no-op with no write/audit), sets the record mode, then calls `saveAuditedLocked` (`270-333`). That writes `devices.json` atomically through Storage, then appends a settings audit entry (`object: "device:<mac>"`, `field: "mode"`, old/new values). If audit is not published, it attempts to restore the previous device bytes; if restore cannot be published, it reports the device change remains stored. It returns the updated item.
3. **No policy side effect.** `SetMode` has no call to Policy Coordinator, Policy Manager, Xray Manager, Transaction Manager or any conntrack code. Grep of non-test Go code shows the only `SetMode` caller is the API handler; production code has no `conntrack` references. Therefore changing a device mode currently persists desired state and audit only; it does not trigger Policy Manager reconciliation and does not terminate any existing connection. The new `always_direct` value is read by the Policy Manager resolver only at the next `Apply`/`Start` attempt (`cmd/vpnmand/main.go:390-405`; `Coordinator.Apply`/`applyMode`). This confirms the Task 205 M-05 gap and the absence of an immediate policy mutation path for device-mode changes at this baseline.
4. **Device identity and IPv4 resolution.** Device identity is the canonical lowercase MAC (`internal/devices/model.go`). The persisted record contains only `id` (MAC), `label`, `mode` (`model.go:45-49`); IP and hostname are not persisted. `analyzeLocked` (`internal/devices/manager.go` around `analyzeLocked`) collects source observations and resolves **one** preferred IPv4 per MAC by rank: fresh neighbour > DHCP lease > other neighbour hint, lowest numeric IPv4 on a tie; `itemFor` exposes that single IP to the UI. `Resolve` (`internal/devices/manager.go:154-166`) returns only `Assignment{MAC, Mode}` for every persisted record. There is no all-address set, no address history, no stale mapping and no tuple/flow data. A MAC can have multiple IPv4 addresses in reality and an IP can later be reused by another device; the current interface cannot represent that. Max devices is 256.
5. **Policy decision and generation.** `internal/policy/policy.go` defines `Desired{Mode, Generation, Reason, UDPPorts, AlwaysDirect []MAC, ProxyMACs, Ingress, TProxyPort}`, `Plan`, `Applied`, `Status`. `Coordinator` increments a process-local generation per apply attempt and returns applied/expected generation, mode, reason, listener readiness, mismatch and emergency in `Status`. `analysis/11` §3 specifies `Decide(ctx, RoutingQuery)` and `RequestInterception`; the current Go `Policy` interface (`policy.go:159-167`) exposes only `Stage`, `Apply`, `Rollback`, `Remove`, `Status`. `Decide`/`RequestInterception` are not implemented in current code, so there is no current API that returns old/new per-device effective decisions for a mutation delta.
6. **Coordinator serialization.** `Coordinator.mu` serializes `Start`, `Disable`, `applyMode`, `Apply`, `Remove`, `Status`/`Recover` and `HandleUnexpectedExit` policy operations (`internal/policy/coordinator.go`). It does not share a lock with Device Manager's `mu`; there is no cross-component transaction.
7. **Policy apply/rollback/recovery.** Current Apply triggers are `policyRuntime.Enable` (Xray start then `coord.Apply`), `policyRuntime.Disable` (`coord.Disable` then Xray stop), `vpnComponent.Start` (fallback policy, Xray start, capture Apply), `vpnComponent.Stop` (Remove then Xray stop), and `handleUnexpectedXrayExit` (`cmd/vpnmand/main.go:402-427`; `policy_integration.go:143-193`; `startup_component.go:78-145`). Backend stages and atomically applies nftables/ip rule/route with readback verification; rollback is limited to proven previously applied generations; Remove is ownership-safe; `vpnmanager.policy.status` and `.remove` expose status and administrative recovery (`internal/api/features.go:80-99`). None of these steps enumerates or deletes conntrack flows.
8. **Transaction Manager.** `internal/txn/txn.go` defines phases P0–P8 and `Transactions` interface, but `Stub` returns `VM_ERR_UNSUPPORTED` for `Begin`, `Status`, `Rollback`, `Recover`; it is registered in `cmd/vpnmand/main.go:440`. There is no transaction journal, no commit/rollback across Device Manager + Policy Manager + termination, and no partial-failure state machine.
9. **Persistence and audit.** Device persistence and audit are as in step 2. Policy Manager has process-local applied/generation state and kernel occupancy checks; no termination progress or termination result is stored or published. REQ-212 policy facts (`desired_policy_generation`, `applied_policy_generation`, listener/policy mismatch, fallback cause) exist in the policy status path; there is no fact for "affected flow set enumerated/termination attempted/succeeded/failed/unknown".
10. **API/ubus for policy.** `vpnmanager.policy` in the registry includes `status`, `set_udp`, `remove`; the API handler currently implements `status` and `remove` (`internal/api/features.go:80-99`) and `vpnmanager.status` carries policy/flow-offload diagnostics. There is no ubus method for flow enumeration or termination. `internal/api/devices.go` has no flow/termination method.

### 8.2 Ownership boundaries (preserved)

| State/resource | Owner | Current implementation |
|---|---|---|
| Device records, mode desired state, device-mode persistence/audit | Device Manager | Implemented (`devices.json`, audit) |
| Effective routing decisions, nftables `inet vpnmanager`, fwmark, `ip rule`, route, TPROXY lifecycle | Policy Manager | Implemented lifecycle backend/coordinator; `Decide`/interception contract not yet in Go interface |
| Xray lifecycle, Xray process, listener readiness, supported Xray APIs | Xray Manager | Implemented process/readiness; only `ObservatoryService` enabled in current compiler |
| Lifecycle serialization and component orchestration | Core | Implemented component start/stop/registration; `vpnComponent` mediates Xray and policy |
| Multi-component approved mutations, transaction phases, commit/rollback | Transaction Manager | Stub; D-06/Phase 6 |
| Terminating affected existing connections | Not yet assigned in code; per `analysis/11` §3.1(8) Transaction/Policy Manager compute affected set and use approved exact mechanism | Absent |

No Device Manager → Policy Coordinator callback exists and none is introduced. Any future D-28 implementation must use the approved mediation/orchestration path (Core/Transaction Manager), not a direct callback.

### 8.3 Interface gaps (design gaps, not permission to add)

The current architecture/interfaces cannot yet represent the complete D-28 operation:

1. old and new effective policy for a specific device and the affected delta;
2. complete current IPv4 address set attributable to the affected MAC (Device Manager exposes one dynamic IP for UI only; `Resolve` has MAC/mode only);
3. affected flow identities (no flow enumeration owner, interface, conntrack capability gate in production, or `CTA_ID`/tuple representation);
4. a preflight/refusal outcome that blocks the whole mutation before persistence/application/deletion (REQ-214 capability check is specified but no termination preflight exists);
5. irreversible termination progress/result facts for state and API (REQ-212 currently covers policy facts only);
6. transaction commit/rollback and partial-failure representation across device state, policy application and irreversible deletion (Transaction Manager stub).

Also recorded as baseline documentation drift for the owner (not edited here): `analysis/10` §16.9 states the generated `api.services` contains `ObservatoryService` and `RoutingService`, while the current compiler/invariants allow only `ObservatoryService`; `analysis/12` §3.8 still contains a Task 200 note that no `vpnmanager.policy` ubus method is registered, while Task 208 added `status`/`remove` in code and other documents. These are not D-28 contradictions; they indicate current implementation/documentation sequencing and must be reconciled in the next authorized task, not silently changed.

## 9. Mechanism comparison matrix

| Mechanism | Resource actually changed | Can identify only affected-device flows | Preserves unrelated sessions | Handles DIRECT and PROXY flows | Same-tuple race | Reversible | Satisfies D-28 | Evidence level |
|---|---|---|---|---|---|---|---|---|
| 1. Full Xray process restart | Xray process, listeners, all Xray sessions/config runtime | No | No — every client VPN/proxy session drops; unrelated devices affected | Restarts engine for all; DIRECT-only flows might survive router restart but are not scoped; listener gap | N/A (no conntrack deletion) | No for sessions; process can be started again | No — violates unrelated-device condition; D-16/D-26 govern no automatic restart; not a per-device solution | SOURCE-VERIFIED for current lifecycle/no auto restart; TARGET NOT TESTED |
| 2. Xray API selective session closure | Would change Xray application sessions only, if API existed | No API to enumerate/match device sessions | Not available | Not applicable — no close API | N/A | No session restoration | No — upstream v26.11.9 exposes no enumeration/ID/close/filtered close; `SubscribeRoutingStats` registered with nil channel and has no handle; fork/patch/new API prohibited (D-15) | SOURCE-VERIFIED (no API in v26.11.9); TARGET NOT TESTED |
| 3. Tachyon/Clash-style per-session deletion | tachyon-core application sessions via Clash API | No — global outbound tag/chain match; empty tag set matches all; `all` closes all; 256 cap truncates | No in `all`/empty modes; partial errors silent | Core sessions only, not Linux state; no DIRECT router-flow deletion | Core session ID race possible; not kernel identity | No | No — not D-28 scope; matches tags, not MAC/tuple; silent errors/cap; deep reload can cold-restart core; Clash excluded (D-41) | SOURCE-VERIFIED (Tachyon commit); TARGET NOT TESTED; comparative only |
| 4. Native conntrack CLI deletion (`conntrack -D` exact filters) | Linux conntrack entries (tuple+zone) | Conditional — filter precision depends on exact tuple/MAC/IP attribution; filters can be exact if supplied | Yes if filters match only affected entries; no global flush | Can filter both original/reply tuples; does not know DIRECT vs PROXY classification unless expressed in tuple/IP selection | Yes — request omits `CTA_ID`; same-tuple replacement is deleted; ENOENT suppressed | No — deletion irreversible; policy rollback does not restore session | Not proven — exact identity across dump/delete is not guaranteed; partial-delete/ENOENT reporting limits; refusal path unproven/no implementation | SOURCE-VERIFIED (conntrack 1.4.8, libnetfilter 1.1.0, Linux 6.12.112); HOST/TARGET NOT TESTED |
| 5. Direct ctnetlink / libnetfilter_conntrack use | Linux conntrack entries; with `CTA_ID`, compare-and-delete | Conditional — requires exact affected-flow enumeration and attribution; custom client can send exact request | Yes if requests target only affected entries; no global flush | Same as row 4; can be combined with classification only through selection logic | Reduced, not eliminated — `CTA_ID` rejects normal replacements; 32-bit hash/object-address reuse/zone-not-hashed residue; dump non-atomic | No — deletion irreversible; no session restore | Not proven strict — probabilistic identity; no current custom client; native library builder omits `CTA_ID`; per-entry reporting possible but not atomic; refusal semantics still required | SOURCE-VERIFIED (kernel compare/delete, libnetfilter builder/parser); HOST/TARGET NOT TESTED |
| 6. nftables policy changes without conntrack deletion | nftables rules/policy, fwmark/ip rule/route, packet path | Yes for packet classification by MAC/IP/port at hook; existing entries retain old state | Yes if rules only affect selected traffic; existing unrelated flows remain | Can classify/route DIRECT and PROXY packets | No deletion race; packet-path classification only | Policy rules mostly reversible; existing conntrack/session state untouched | No — does not terminate affected existing conntrack entries; D-28 explicitly requires affected existing connections terminated (not policy-only); optional `reject with tcp reset` is packet-path and does not delete state | SOURCE-VERIFIED/architecture; TARGET NOT TESTED |

No mechanism is selected as the final architecture in this report. Owner decisions in §11 remain open.

## 10. Corrected D-28 interpretation

### 10.1 Exact approved wording (unchanged)

D-28 (`analysis/14` §1.13):

> **D-28 — Immediate policy changes and affected connections.** Policy changes apply immediately. Only existing connections affected by the change are terminated; there is no global conntrack flush and unrelated devices are not affected. Before confirmation the UI shows the approved warning `Изменение применится немедленно. Текущие соединения устройства могут быть разорваны, после чего трафик будет обрабатываться по новым правилам.` The exact affected-flow identification and termination mechanism is specified and technically verified in Phase 6.

REQ-204 (`analysis/17`):

> **REQ-204** — Immediate policy changes with termination of only affected existing connections: no global conntrack flush, no unrelated-device impact; exact affected MAC/tuple identification and termination mechanism verified (`conntrack` exact filters); show approved warning before confirmation; refuse if exact safe termination cannot be guaranteed.

### 10.2 The five distinctions

1. **Deleting a Linux conntrack entry** — removes kernel connection-tracking state (and NAT binding state) for a tuple/zone. It sends no endpoint signal and can be identity-guarded only by an optional `CTA_ID` comparison.
2. **Closing an application-level proxy session** — ends an Xray/tachyon-core outbound or proxy session tracked by that application's own connection table. It is not the same object and does not imply conntrack deletion.
3. **Closing an Xray process socket** — ends listen/outbound sockets owned by the Xray process; no such per-session API exists upstream.
4. **Forcing a client-visible TCP or UDP failure** — an observed endpoint effect (timeout, reset, drop, NAT rebind) depending on packets after the state change; not a single router operation guaranteed by conntrack deletion.
5. **Sending TCP RST/FIN or QUIC `CONNECTION_CLOSE`** — endpoint/protocol-specific signals. No approved normative source requires these for D-28; QUIC has no TCP-style reset and UDP has no L4 teardown signal.

### 10.3 What the approved requirement requires

- Policy changes apply immediately (no waiting for connection timeout).
- Only existing connections affected by the change are terminated; unrelated devices are not affected; no global conntrack flush.
- The approved warning text is shown before confirmation.
- The exact affected-flow identification and termination mechanism is specified and technically verified in Phase 6; exact affected MAC/tuple identification uses the approved exact-filter mechanism.
- If exact safe identification cannot be guaranteed, the operation is refused (whole policy mutation, not just a sub-step).
- Under the approved architecture (`analysis/10` §16.6; `analysis/11` §3.1(8)), the termination object is the matching existing conntrack entries.

### 10.4 What remains implementation/verification detail

- Whether a mechanism uses the native `conntrack` CLI or a custom ctnetlink client (subject to owner decision and exact-identity acceptance).
- How the affected MAC→complete IPv4 set and tuple/zone set are derived, and how refusal is reported.
- Per-entry outcome reporting, partial-deletion handling, retry rules and transaction ordering.
- What client-visible side effect occurs for TCP, UDP and QUIC after state removal; this must be described honestly and target-verified where required, but is not an additional endpoint-teardown requirement.
- TCP RST/FIN or QUIC `CONNECTION_CLOSE` would be an optional packet-path/application capability requiring separate owner approval and evidence; it must not be imposed as a D-28 prerequisite.

## 11. Open technical questions and owner decisions

No final architecture is selected while these remain open. Each item states verified facts, unknowns, impact on M-05, and the smallest next step.

1. **Identity guarantee threshold.** Verified: `CTA_ID` is an almost-unique 32-bit hash, not a generation counter; zone is not hashed; tuple+zone+`CTA_ID` rejects normal replacements but not all collisions/reuse. Unknown: whether the owner accepts this probabilistic compare-and-delete as "exact safe identification" for D-28, or requires a strict guarantee (which no current mechanism provides). Impact: determines whether a `CTA_ID`-based design is permissible or the only safe D-28 behavior is refusal. Smallest next step: owner decision on open technical requirement; no code change.
2. **Custom netlink client authorization.** Verified: libnetfilter_conntrack 1.1.0 and `conntrack` 1.4.8 do not emit `CTA_ID`; kernel supports it; a raw ctnetlink client could. Unknown/not authorized: whether a custom client is allowed (current task and prior task boundaries forbid implementing one). Impact: without it, native CLI cannot use `CTA_ID` and is tuple-only. Smallest next step: owner decision; if approved, a separate implementation-design task with exact API/dependency/security review.
3. **Device IPv4 attribution interface.** Verified: Device Manager persists only MAC/label/mode and exposes one dynamic preferred IPv4 for the UI; `Resolve` returns MAC/mode; multiple/stale/reused IPv4 addresses are not represented. Unknown: the approved source and ownership for a complete, current address set at mutation time (e.g., discovery sources vs conntrack/neighbour data) and stale/reuse handling. Impact: affected-flow selection cannot be exact without this. Smallest next step: design a read-only attribution contract in the next task without changing Device Manager's ownership or adding a DM→Policy callback.
4. **Meaning of "terminated" for TCP/UDP/QUIC and reporting wording.** Verified: conntrack deletion sends no signals and cannot restore; D-28 has no endpoint-teardown clause. Unknown: whether the owner expects any client-visible closure beyond state removal (would be a new approved requirement) and how UI/diagnostics should describe "may be broken". Impact: affects acceptance evidence for scenario 267/TV-05 and UI wording (warning text itself must remain exact). Smallest next step: confirm that state removal + immediate policy is the required behavior; record any extra requirement explicitly.
5. **Whole-mutation refusal and Transaction Manager ordering.** Verified: there is no Transaction Manager implementation; policy apply currently occurs without connection termination; policy rollback cannot restore deleted conntrack. Unknown: approved transaction phase ordering, where preflight refusal sits, how irreversible termination progress is represented and committed, and retry rules after partial deletion. Impact: required for D-28 failure semantics and D-06. Smallest next step: owner approves scope for a Transaction Manager/D-28 design task; this report does not design it.
6. **Xray session closure requirement.** Verified: Xray v26.11.9 has no active-connection inventory/close API; current VPN Manager enables only ObservatoryService; Xray restart affects all devices and D-16/D-26 forbid automatic restart. Unknown: whether any separate application-session closure is required at all; no approved source says so. Impact: determines whether a future capability gap needs reconsideration or remains out of scope. Smallest next step: owner confirms Xray session closure is not required by D-28; no fork/new API.
7. **Target conntrack capability and TV-05.** Verified from source only: `conntrack` is not default-installed, package metadata 1.4.8-r1, no patches change behavior; exact same-tuple replacement, ENOENT output, partial deletion, Flow Offload interaction and two-client scenario 267 are not target-tested. Unknown: target tool presence/version and runtime behavior. Impact: TV-05 remains NOT TESTED; M-05 remains open. Smallest next step: only under an authorized target test window and after a mechanism/design decision; do not run traffic tests in this task.
8. **Baseline documentation drift.** Verified: `analysis/10` §16.9 describes `ObservatoryService` + `RoutingService`, while the current compiler/invariants allow only `ObservatoryService`; `analysis/12` §3.8 retains a Task 200 note superseded by Task 208's `policy.status`/`policy.remove`. Impact: none on D-28 wording, but affects consistency review. Smallest next step: reconcile in the next authorized documentation/implementation task; no normative text was changed here.

Residual risks carried forward: probabilistic `CTA_ID`; incomplete device IP attribution; native CLI ENOENT/partial-delete ambiguity; irreversible deletion; no Transaction Manager; no Xray per-session API; deep-reload/cold-restart side effects in Tachyon are not a model; all target behavior untested; documentation drift listed above.

## 12. Recommended scope for the next implementation-design task

Do not implement M-05 in this task. The next task should be a bounded design/handoff task that:

1. Preserves D-28 and REQ-204 exactly, including the approved warning text and refusal rule; does not require RST/FIN/QUIC `CONNECTION_CLOSE` unless the owner explicitly adds it.
2. Defines the termination object as removal of the exact affected existing conntrack entries, and keeps Xray/tachyon-core application-session closure separate; does not use Xray restart for per-device policy changes and does not add an Xray fork, patch, new API or Clash/Mihomo dependency.
3. Resolves owner decisions in §11: acceptable identity guarantee (probabilistic `CTA_ID` compare-and-delete vs refusal-only), authorization/feasibility of a ctnetlink client using `CTA_ID`, complete device IPv4 attribution contract and ownership, and the exact whole-mutation refusal condition.
4. Specifies a preflight that refuses the whole policy mutation before desired-state persistence, effective policy application and any deletion when safe identification/termination cannot be guaranteed; defines how refusal is reported through the existing policy/diagnostics/state surface without claiming success.
5. Specifies Transaction Manager ownership and phase ordering for the future mutation: desired-state persistence, effective policy application, irreversible termination, commit and rollback, including explicit partial/irreversible progress and retry rules; keeps no direct Device Manager→Policy Coordinator callback. No implementation is authorized by this report.
6. If a `CTA_ID` mechanism is approved for design, documents the netlink request/ACK, byte order, zone/tuple selection, per-entry result reporting, ENOENT semantics, partial-deletion behavior and residual race acceptance; if not, documents the strict refusal path and what capability/condition would make it safe later.
7. Aligns any new policy/status facts with REQ-212/REQ-213 without modifying approved requirements; keeps TV-05 NOT TESTED until authorized target verification.
8. Plans host/namespace tests and AX3000T scenario 267/272 tests separately: two-client affected/unrelated flows, no global flush, exact warning, same-tuple replacement, ENOENT/partial failure, capability missing (`conntrack`, kernel netlink), Flow Offload interaction, and honest evidence labels.

Acceptance criteria for the future design task should include: exact wording and normative traceability preserved; no invented endpoint requirement; whole-operation refusal proven consistent; every technical claim tied to exact-version source or explicitly labelled inference/unverified; unresolved owner decisions listed rather than guessed.

## 13. Evidence and limitations

### 13.1 Key claims and evidence

| Claim | Label | Exact source |
|---|---|---|
| D-28 requires immediate policy change, affected-only termination, no global flush, warning text, Phase 6 exact mechanism | DOCUMENTED | `analysis/14` §1.13 D-28; `analysis/17` REQ-204 |
| REQ-204 requires exact affected MAC/tuple identification and refuses when exact safe termination cannot be guaranteed | DOCUMENTED | `analysis/17` REQ-204 |
| Architecture defines termination as exact-filter deletion of matching conntrack entries | DOCUMENTED | `analysis/10` §16.6; `analysis/11` §3.1 item 8 |
| No endpoint RST/FIN/QUIC close requirement in D-28/REQ-204 | DOCUMENTED (absence checked in cited normative text) | `analysis/14` D-28; `analysis/17` REQ-204 |
| `CT_DELETE` is dump (`GET`/`NLM_F_DUMP`) then per-entry `DELETE` with `NLM_F_ACK` | SOURCE-VERIFIED | `conntrack-tools-1.4.8/src/conntrack.c:3348-3375`, `2427-2465` |
| Delete callback suppresses per-entry `ENOENT`; other delete errors call `exit_error`; callback returns `MNL_CB_OK` | SOURCE-VERIFIED | `src/conntrack.c:1970-2022`, `925-941`, `3607-3615` |
| ENOENT path prints uninitialized `buf` and increments `counter`; it does not print the entry | SOURCE-VERIFIED | `src/conntrack.c:1977,1992-1999,2013-2017` |
| Command exits 0 when no non-ENOENT error occurs; non-zero on other delete/dump errors | SOURCE-VERIFIED | `src/conntrack.c:3607-3615`, `3856`; `libmnl-1.0.5/src/callback.c:19-97`, `159-163` |
| Dump interruption (`NLM_F_DUMP_INTR`) returns `EINTR` failure; earlier deletions remain | SOURCE-VERIFIED | `libmnl-1.0.5/src/callback.c:69-73`; `src/conntrack.c:2427-2449` |
| libnetfilter_conntrack parses `CTA_ID` but `nfct_nlmsg_build` does not emit it | SOURCE-VERIFIED | `libnetfilter_conntrack-1.1.0/src/conntrack/parse_mnl.c:888-891,996-999`; `build_mnl.c:453-595` (no `CTA_ID`) |
| Kernel dump includes `CTA_ID`; delete validates `CTA_ID` only when present; mismatch returns `-ENOENT` | SOURCE-VERIFIED | Linux 6.12.112 `net/netfilter/nf_conntrack_netlink.c:512-522,552-560,1588-1641` |
| `nf_ct_get_id` is 32-bit siphash pseudo-ID of ct/master/netns/orig tuple; almost-unique; no generation; zone not hashed | SOURCE-VERIFIED | `net/netfilter/nf_conntrack_core.c:474-506` |
| Tuple/zone lookup does not compare ID; reference protects lifetime, not cross-dump identity | SOURCE-VERIFIED | `nf_conntrack_core.c:699-714,817-841` |
| `nf_ct_delete` sends no RST/FIN and closes no socket | SOURCE-VERIFIED | `nf_conntrack_core.c:658-696` |
| TCP `tcp_retries2` default 15; 924.6 s hypothetical lower bound in Linux 6.12.112 docs | SOURCE-VERIFIED (source + documentation in exact kernel archive) | `include/net/tcp.h:105`; `Documentation/networking/ip-sysctl.rst:697-713` |
| `nf_conntrack_tcp_loose` defaults to 1 in 6.12.112 | SOURCE-VERIFIED | `net/netfilter/nf_conntrack_proto_tcp.c:1635-1638` |
| Tachyon `apply_routing_profile` persists state before core operation; deep reload may cold-restart core | SOURCE-VERIFIED | Tachyon `5bb89ae...` `src/routing_profiles.rs:970-1080`; `src/core_mgr.rs:3090-3116,4019-4295` |
| Tachyon `kick_stale_connections`: Clash API GET/DELETE, chain tag match, 256 cap, ignored errors, empty tags match all, `all` closes all | SOURCE-VERIFIED | `src/routing_profiles.rs:878-968` |
| Tachyon filtered close API and ubus close entries; errors ignored/`ok:true` with failures | SOURCE-VERIFIED | `src/api.rs:1809-1962,9777+`; `src/ubus_bridge.rs:8945-8957` |
| Xray v26.11.9 registered services and methods; no connection API | SOURCE-VERIFIED | `infra/conf/api.go:16-49`; `app/proxyman/command/command.proto`; `app/stats/command/command.proto`; `app/observatory/command/command.proto`; `app/router/command/command.proto`; `app/commander/commander.go`; `app/*/command/command.go` |
| Xray registered `RoutingService` constructs server with nil routing-stats channel; `SubscribeRoutingStats` returns "Routing statistics not enabled." | SOURCE-VERIFIED | `app/router/command/command.go:85-110,143-152`; `NewRoutingServer` callers search |
| `RoutingContext` has no connection ID/handle or close method; stream is event-based | SOURCE-VERIFIED | `app/router/command/command.proto:17-31,119-133`; `command.go:107-135` |
| Current VPN Manager enables only `ObservatoryService`; no production `RoutingService` usage | SOURCE-VERIFIED | `internal/xray/compiler.go:31,114`; `internal/xray/invariants.go:242-244`; grep of `internal`/`cmd` non-test Go |
| Device Manager `SetMode` persists + audits only; no policy reconciliation; no conntrack code in production | SOURCE-VERIFIED | `internal/devices/manager.go:207-235,270-333`; `internal/api/devices.go:96-113`; production grep |
| Device Manager resolves one dynamic IPv4 for UI; `Resolve` returns MAC/mode only | SOURCE-VERIFIED | `internal/devices/model.go:45-49`; `internal/devices/manager.go:154-166` and `analyzeLocked`/`itemFor`; `cmd/vpnmand/main.go:390-405` |
| Policy generation/status exists; `Decide`/`RequestInterception` not in current `Policy` interface; Transaction Manager stub | SOURCE-VERIFIED | `internal/policy/policy.go:159-167`; `internal/policy/coordinator.go`; `internal/txn/txn.go`; `internal/api/features.go:80-99` |
| No approved architecture selects a final D-28 mechanism; no implementation performed | DOCUMENTED / current task scope | this report; `analysis/211` M-05 |
| Target behavior, same-tuple replacement, Flow Offload interaction, conntrack tool presence, client-visible TCP/UDP/QUIC effects | UNVERIFIED / NOT TESTED | no host, namespace or target test executed |

### 13.2 Commands and checks actually executed

- Repository preflight: `git rev-parse --show-toplevel`, `git branch --show-current`, `git rev-parse HEAD`, `git status --porcelain=v1`, `git rev-parse work origin/work main origin/main`, `git log --oneline -5`. Result: branch `work`, HEAD and `origin/work` `16107d1...`, `main`/`origin/main` `4ce3471...`, only `.wsl_tmp_config` and `task77-documentation-corrections.patch` untracked.
- Exact archive verification: `sha256sum conntrack-tools-1.4.8.tar.xz libnetfilter_conntrack-1.1.0.tar.xz linux-6.12.112.tar.xz`, plus libmnl 1.0.5 download/hash. Result: all hashes matched the recorded values.
- Source provenance: `git ls-remote https://github.com/XTLS/Xray-core refs/tags/v26.11.9` returned `676eaf66...`; GitHub API confirmed Xray and Tachyon commits; raw files fetched at the pinned Tachyon commit; shallow clone of Xray at `v26.11.9` verified `git rev-parse HEAD`.
- Exact source inspection: line-numbered reads of conntrack-tools 1.4.8, libnetfilter_conntrack 1.1.0, libmnl 1.0.5, Linux 6.12.112, Xray v26.11.9, Tachyon `5bb89ae...`, OpenWrt package metadata/patches, and current VPN Manager Go files; `grep` checks for `CTA_ID`, `ENOENT`, conntrack production references, Xray API usage, `SetMode` callers and policy Apply callers.
- Documentation checks after edits: `git diff --check`, review of complete diff, link/path check, D-28/REQ-204 unchanged check, verification that only intended documentation files are staged. Results are recorded in the owner summary after commit/push.

### 13.3 Tests not run and why

- No Go unit/race/namespace tests: no production code or test code was changed; the task is documentation/read-only research.
- No host emulation or target-router operations, no AX3000T access, no traffic generation, no conntrack deletion experiment, no package installation/removal, no Xray/Tachyon execution, no router restart or firewall/routing/UCI change.
- Source inspection is not a runtime test. HOST-TESTED and TARGET-TESTED remain not claimed; TV-05, scenario 267 and scenario 272 remain NOT TESTED.

### 13.4 Boundary confirmations

- No production Go code, tests, API/ACL, data models, normative decisions (D-28, REQ-204, etc.), packages, router state, DNS/firewall/routing/UCI/Flow Offload were changed.
- `main` and `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge into `main`; no reset/rebase/amend/force-push/branch deletion.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved and not read or staged.
- The original Task212-R1 and Task212-R2 reports remain available with historical content preserved; only a correction notice was added at the top of each.
- M-05 remains open; D-28 is not implemented; Phase 6 is not complete or accepted; the Pre-deployment Safety Gate remains blocked. Publication is not owner acceptance.
