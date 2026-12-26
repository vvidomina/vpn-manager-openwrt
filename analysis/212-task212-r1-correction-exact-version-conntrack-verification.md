# Task212-R1-Correction — Exact-Version Conntrack Delete Verification

> **Correction notice (2026-12-26, Task212-R2-Correction).** The original research and historical baseline below are preserved unchanged. This report is superseded in part by `analysis/212-task212-r2-correction-d28-xray-tachyon-api.md`. Superseded conclusions/detail: (1) §7.5/§8.2 say the delete callback on `ENOENT` "still prints the entry"; exact conntrack-tools 1.4.8 `mnl_nfct_delete_cb` jumps to `done` before `buf` is formatted, so it prints an uninitialized buffer (undefined output), while still incrementing the printed counter. The ENOENT suppression, exit-status consequence and partial-delete limits remain source-confirmed and are refined in §4 of the correction report. (2) §3.6's `--id` note is clarified: `--id` only filters dumped entries in userspace; the delete request still carries no `CTA_ID`, so it does not protect against same-tuple replacement. (3) The conclusion that native tuple-only deletion is not identity-preserving stands and is not superseded.

## 1. Scope and repository state

This report is the read-only research deliverable for Task212-R1-Correction. It verifies the exact conntrack delete path for D-28 / REQ-204. It does not implement, test on target hardware, or change repository state.

Repository state observed before research:

- Branch: `work`
- HEAD: `ee0a72f1abfefb11cc27fcb2ca0d2f916eaac041`
- `origin/work`: `ee0a72f1abfefb11cc27fcb2ca0d2f916eaac041`
- `main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- Tracked working tree: clean
- Protected untracked files preserved and not read or modified: `.wsl_tmp_config`, `task77-documentation-corrections.patch`
- No Task212 or Task212-R1 report existed before this task. This report is the first file at the required path.

No production code, tests, documentation other than this report, Git refs, packages, or router state were changed.

## 2. Exact source versions, URLs, archive hashes and package patches

### 2.1 Repository and OpenWrt source provenance

| Item | Value |
|---|---|
| OpenWrt core repository | `https://github.com/openwrt/openwrt.git` |
| OpenWrt core commit | `64900e756efa667774214f9c6b17c113222e01f7` |
| OpenWrt core tag | `v25.12.6` |
| OpenWrt packages feed repository | `https://github.com/openwrt/packages.git` |
| OpenWrt packages feed commit | `58bf5fea64eb187bb616ee52ac44763f4a480886` |
| Kernel version declaration | `target/linux/generic/kernel-6.12`, line 1: `LINUX_VERSION-6.12 = .112` |
| Kernel hash declaration | `target/linux/generic/kernel-6.12`, line 2: `LINUX_KERNEL_HASH-6.12.112 = 164dc9d1f6c93c61a15e1f071c48379b467f2b17c469cce7223471968208ed03` |

### 2.2 Upstream source archives

| Source | URL | SHA-256 | Result |
|---|---|---|---|
| conntrack-tools 1.4.8 | `https://netfilter.org/pub/conntrack-tools/conntrack-tools-1.4.8.tar.xz` | `067677f4c5f6564819e78ed3a9d4a8980935ea9273f3abb22a420ea30ab5ded6` | Verified independently |
| libnetfilter_conntrack 1.1.0 | `https://netfilter.org/pub/libnetfilter_conntrack/libnetfilter_conntrack-1.1.0.tar.xz` | `67edcb4eb826c2f8dc98af08dabff68f3b3d0fe6fb7d9d0ac1ee7ecce0fe694e` | Verified independently |
| Linux 6.12.112 | `https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.12.112.tar.xz` | `164dc9d1f6c93c61a15e1f071c48379b467f2b17c469cce7223471968208ed03` | Verified independently |

The hashes match the OpenWrt package declarations and the hashes reported by the previous Task212-R1 work.

### 2.3 OpenWrt package metadata

`conntrack-tools` package recipe (`/tmp/openwrt-packages/net/conntrack-tools/Makefile`):

- `PKG_NAME:=conntrack-tools`
- `PKG_VERSION:=1.4.8`
- `PKG_RELEASE:=1`
- `PKG_SOURCE:=conntrack-tools-1.4.8.tar.xz`
- `PKG_SOURCE_URL:=https://netfilter.org/pub/conntrack-tools/`
- `PKG_HASH:=067677f4c5f6564819e78ed3a9d4a8980935ea9273f3abb22a420ea30ab5ded6`

`libnetfilter_conntrack` package recipe (`/tmp/openwrt-src/package/libs/libnetfilter-conntrack/Makefile`):

- `PKG_NAME:=libnetfilter_conntrack`
- `PKG_VERSION:=1.1.0`
- `PKG_RELEASE:=1`
- `PKG_SOURCE:=libnetfilter_conntrack-1.1.0.tar.xz`
- `PKG_SOURCE_URL:=https://www.netfilter.org/projects/libnetfilter_conntrack/files`
- `PKG_HASH:=67edcb4eb826c2f8dc98af08dabff68f3b3d0fe6fb7d9d0ac1ee7ecce0fe694e`

Kernel package declaration (`/tmp/openwrt-src/target/linux/generic/kernel-6.12`):

- `LINUX_VERSION-6.12 = .112`
- `LINUX_KERNEL_HASH-6.12.112 = 164dc9d1f6c93c61a15e1f071c48379b467f2b17c469cce7223471968208ed03`

### 2.4 Package patches

- The `conntrack-tools` OpenWrt package directory contains `Makefile` and `files/conntrackd.init`. It contains no patch files.
- The `libnetfilter_conntrack` OpenWrt package directory contains only `Makefile`. It contains no patch files.
- A search for `nf_ct_get_id`, `ctnetlink_del_conntrack`, and `CTA_ID` in `/tmp/openwrt-src/target/linux/generic` returned no matches.
- The only conntrack-related kernel patch in the generic target is `target/linux/generic/pending-6.12/600-netfilter_conntrack_flush.patch`. It adds a `/proc` write path for flushing conntrack entries by address. It does not modify `ctnetlink_del_conntrack`, `nf_conntrack_find_get`, `nf_ct_get_id`, or `CTA_ID` validation.

Conclusion: no OpenWrt package or kernel patch changes the verified delete behaviour.

## 3. Userspace call/data-flow trace

All paths below are in the extracted conntrack-tools 1.4.8 source unless stated otherwise.

### 3.1 Command dispatch

`src/conntrack.c:3352-3381` handles `CT_DELETE`:

1. Opens the modifier netlink socket if needed.
2. Calls `nfct_filter_init(cmd)`.
3. Creates a dump filter with L3 family and optional mark.
4. Calls `nfct_mnl_dump(sock, NFNL_SUBSYS_CTNETLINK, IPCTNL_MSG_CT_GET, mnl_nfct_delete_cb, cmd, filter_dump)`.
5. Destroys the dump filter.

Thus deletion is implemented as a dump followed by per-entry delete requests. It is not a single atomic kernel operation.

### 3.2 Dump callback

`src/conntrack.c:1970-2022`, function `mnl_nfct_delete_cb`:

1. Allocates a new `struct nf_conntrack *ct`.
2. Calls `nfct_nlmsg_parse(nlh, ct)`.
3. Applies userspace filters through `nfct_filter(cmd, ct, cur_tmpl)`.
4. If the entry passes the filters, calls `nfct_mnl_request(modifier_sock, NFNL_SUBSYS_CTNETLINK, nfct_get_attr_u8(ct, ATTR_ORIG_L3PROTO), IPCTNL_MSG_CT_DELETE, NLM_F_ACK, NULL, ct, NULL)`.
5. If that request fails with `ENOENT`, the callback treats the entry as already vanished and continues.
6. If it fails with another errno, the process calls `exit_error`.
7. Prints the entry and increments `counter`.
8. Destroys `ct` and returns `MNL_CB_OK`.

Important observations:

- The parsed dump entry `ct` is the object used for the delete request.
- The callback does not compare or transmit `ATTR_ID` before deletion. It does not call `nfct_set_attr` or otherwise add `CTA_ID`.
- `cur_tmpl` and `cmd` are used only for userspace filtering, not for the netlink delete identity.

### 3.3 Delete request construction

`src/conntrack.c:2485-2500`, function `nfct_mnl_request`:

1. Puts a netlink header with `nfct_mnl_nlmsghdr_put`.
2. If `ct` is non-NULL, calls `nfct_nlmsg_build(nlh, ct)`.
3. Calls `nfct_mnl_talk`.

The delete request is therefore built entirely by `nfct_nlmsg_build` from the parsed dump entry.

### 3.4 Attribute parsing from the dump

`/tmp/libnetfilter_conntrack-1.1.0/src/conntrack/parse_mnl.c`:

- `nfct_nlmsg_parse` at lines 1035-1040.
- `CTA_ID` validation is in the attribute callback at line 888.
- `CTA_ID` is parsed and stored at lines 996-998:

```c
if (tb[CTA_ID]) {
    ct->id = ntohl(mnl_attr_get_u32(tb[CTA_ID]));
    set_bit(ATTR_ID, ct->head.set);
}
```

Thus the kernel-provided ID is present in the in-memory object after parsing. The kernel dump includes `CTA_ID` through `ctnetlink_dump_id` at `net/netfilter/nf_conntrack_netlink.c:511-520`, and `ctnetlink_dump_info` at `net/netfilter/nf_conntrack_netlink.c:544-557` calls it.

### 3.5 Delete request builder

`/tmp/libnetfilter_conntrack-1.1.0/src/conntrack/build_mnl.c`, function `nfct_nlmsg_build` at lines 453-600:

- It emits `CTA_TUPLE_ORIG` and `CTA_TUPLE_ZONE` when original tuple or zone attributes are set.
- It emits `CTA_TUPLE_REPLY` and `CTA_TUPLE_ZONE` when reply tuple or zone attributes are set.
- It emits many other attributes parsed from the dump entry, including status, timeout, mark, secmark, counters, helper, labels, and synproxy-related attributes.
- It does not emit `CTA_ID`. A search of `build_mnl.c` for `CTA_ID` returns no match. The only `id` references in that file are ICMP/ICMPv6 protocol IDs, not conntrack instance IDs.

Therefore the delete request carries the connection tuples and zones, but not the conntrack instance ID.

### 3.6 CLI `--id` path

The conntrack CLI supports `-i` / `--id` and maps it to `ATTR_ID` at `src/conntrack.c:458`. That value can be used as a userspace filter: `nfct_filter` calls `nfct_cmp` with `NFCT_CMP_ALL`, and `cmp_meta` compares `ATTR_ID` when both objects have it set. This can reduce the set of dump entries selected for deletion.


## 4. Exact emitted delete-request attributes

For a normal IPv4/IPv6 TCP or UDP connection, the delete request contains at least:

- `CTA_TUPLE_ORIG`, including source and destination addresses, ports or ICMP identifiers, protocol number, and L3 protocol.
- `CTA_TUPLE_ZONE` for the original direction, if `ATTR_ORIG_ZONE` is set.
- `CTA_TUPLE_REPLY`, including reply addresses, ports or ICMP identifiers, protocol number, and L3 protocol.
- `CTA_TUPLE_ZONE` for the reply direction, if `ATTR_REPL_ZONE` is set.
- Possibly `CTA_STATUS`, `CTA_TIMEOUT`, `CTA_MARK`, `CTA_SECMARK`, counters, helper, labels, NAT, sequence adjustment, and synproxy attributes, because they were parsed from the dump and the builder emits them when their bits are set.

The request does not contain `CTA_ID`.

The kernel delete handler consumes only `CTA_TUPLE_ORIG` or `CTA_TUPLE_REPLY`, `CTA_ZONE`, and optionally `CTA_ID`. Other attributes in the delete request are not used to select the connection. The selection key is the tuple plus zone.

Original and reply tuples can both be present. The kernel handler checks `CTA_TUPLE_ORIG` first and uses it if present and `CTA_FILTER` is absent. Otherwise it checks `CTA_TUPLE_REPLY`. The dump entry parsed by userspace normally contains both tuples, so the original tuple is used.

## 5. Kernel delete-handler trace

All paths below are in Linux 6.12.112 unless stated otherwise.

### 5.1 Delete handler

`net/netfilter/nf_conntrack_netlink.c:1590-1641`, function `ctnetlink_del_conntrack`:

1. Parses zone from `CTA_ZONE` through `ctnetlink_parse_zone` at lines 912-913 and 1387-1400.
2. If `CTA_TUPLE_ORIG` is present and `CTA_FILTER` is absent, parses the original tuple at lines 1596-1599.
3. Otherwise, if `CTA_TUPLE_REPLY` is present and `CTA_FILTER` is absent, parses the reply tuple at lines 1600-1603.
4. Otherwise, treats the request as a flush operation at lines 1604-1609.
5. Calls `nf_conntrack_find_get(info->net, &zone, &tuple)` at line 1611.
6. If no entry is found, returns `-ENOENT` at line 1612.
7. Converts the hash to `struct nf_conn *` at line 1626.
8. If `CTA_ID` is present, compares it to `nf_ct_get_id(ct)` at lines 1628-1635. On mismatch, releases the reference and returns `-ENOENT`.
9. Calls `nf_ct_delete(ct, ...)` at line 1637.
10. Releases the reference at line 1638 and returns 0.

Because the native request has no `CTA_ID`, step 8 is skipped. The kernel deletes the first confirmed connection matching the tuple and zone.

### 5.2 Tuple lookup and identity

`net/netfilter/nf_conntrack_core.c:818-841`, function `nf_conntrack_find_get`:

1. Takes the RCU read lock.
2. Calls `__nf_conntrack_find_get`.
3. `____nf_conntrack_find` searches the hash table by tuple, zone, and net namespace.
4. If a candidate is found, increments its reference count and re-checks the key.
5. If the key changed, releases the reference and returns no match.

`nf_ct_key_equal` at `net/netfilter/nf_conntrack_core.c:700-712` requires:

- tuple equality;
- zone equality;
- the connection is confirmed;
- the same network namespace.

It does not compare `nf_ct_get_id()`.

This lookup protects the object from being freed while it is referenced. It does not prove that the object is the same connection instance that appeared in an earlier dump. It proves only that a confirmed connection with the same tuple, zone, and net namespace exists at lookup time.

### 5.3 Deletion

`net/netfilter/nf_conntrack_core.c:658-697`, function `nf_ct_delete`:

1. Sets `IPS_DYING_BIT`. If already set, returns false.
2. Records timestamp information if available.
3. Sends an `IPCT_DESTROY` event.
4. If event delivery fails, performs list removal and event-cache handling.
5. Otherwise removes the entry from the lists and calls `nf_ct_put`.

This function deletes conntrack state. It does not send TCP RST or FIN. It does not directly close a user-space socket. Client-visible effects depend on later packet processing and on whether the application or NAT state times out.

### 5.4 Dump behaviour

`net/netfilter/nf_conntrack_netlink.c:1189-1260`, function `ctnetlink_dump_table`:

- Iterates the conntrack hash table under RCU/bucket locks.
- Includes `CTA_ID` in every entry through `ctnetlink_dump_info`.
- Uses `cb->args[1]` to resume when a message does not fit in the current skb.
- Returns the number of bytes in the skb.

The dump and delete are separate kernel operations. There is no transaction or identity token passed from dump to delete except the tuple and zone.

## 6. `nf_ct_get_id()` semantics and limitations

`net/netfilter/nf_conntrack_core.c:478-506`:

```c
/* Generate a almost-unique pseudo-id for a given conntrack.
 *
 * intentionally doesn't re-use any of the seeds used for hash
 * table location, we assume id gets exposed to userspace.
 *
 * Following nf_conn items do not change throughout lifetime
 * of the nf_conn:
 *
 * 1. nf_conn address
 * 2. nf_conn->master address (normally NULL)
 * 3. the associated net namespace
 * 4. the original direction tuple
 */
u32 nf_ct_get_id(const struct nf_conn *ct)
{
    static siphash_aligned_key_t ct_id_seed;
    unsigned long a, b, c, d;

    net_get_random_once(&ct_id_seed, sizeof(ct_id_seed));

    a = (unsigned long)ct;
    b = (unsigned long)ct->master;
    c = (unsigned long)nf_ct_net(ct);
    d = (unsigned long)siphash(&ct->tuplehash[IP_CT_DIR_ORIGINAL].tuple,
                               sizeof(ct->tuplehash[IP_CT_DIR_ORIGINAL].tuple),
                               &ct_id_seed);
#ifdef CONFIG_64BIT
    return siphash_4u64((u64)a, (u64)b, (u64)c, (u64)d, &ct_id_seed);
#else
    return siphash_4u32((u32)a, (u32)b, (u32)c, (u32)d, &ct_id_seed);
#endif
}
```

Established facts:

- Return type is `u32`, a 32-bit value.
- The ID is a siphash-derived pseudo-ID, not a monotonic counter or generation number.
- The kernel comment calls it "almost-unique".
- The inputs are the `nf_conn` pointer, master pointer, net namespace pointer, and a hash of the original tuple.
- The seed is initialized once with `net_get_random_once`.
- The ID is stable for the lifetime of the `nf_conn` object because the documented inputs do not change.
- A different `nf_conn` object at a different address normally produces a different ID, but this is probabilistic, not guaranteed.
- Object-address reuse can reproduce the same pointer input. The other inputs can also coincide for a replacement connection with the same tuple, zone, and net namespace. The kernel does not provide a separate generation counter.
- A 32-bit collision is theoretically possible because the output space is 32 bits and the construction is a hash, not an injective counter.
- The kernel API does not provide a stronger identity guarantee for this delete operation. `CTA_ID` validation is optional and is performed only if the request includes `CTA_ID`.

Therefore `CTA_ID` provides an additional probabilistic identity check. It does not provide strict uniqueness.

## 7. Same-tuple replacement race analysis

Consider this sequence:

1. A dump returns connection A with tuple T and zone Z.
2. A disappears.
3. Connection B is created with the same tuple T and zone Z.
4. The old dump callback sends a delete request.

### 7.1 Native tuple-only deletion

The native delete request contains T and Z, but not `CTA_ID`. The kernel calls `nf_conntrack_find_get`, finds B if B exists, and calls `nf_ct_delete` on B. The delete succeeds. The native command cannot distinguish deletion of A from deletion of B. This is the M-01 finding.

### 7.2 Deletion carrying the original `CTA_ID`

If a request carried A's original `CTA_ID`, the kernel would find B and compare B's current ID to A's ID. Because B is a different object and may have a different pointer or tuple hash, the IDs would normally differ, and the kernel would return `-ENOENT` without deleting B. This is the protection that `CTA_ID` can provide.

However, this protection is not absolute:

- It depends on the request actually including `CTA_ID`.
- The ID is only almost-unique.
- Object-address reuse and identical other inputs could reproduce the same ID.
- A 32-bit collision is theoretically possible.

### 7.3 ID mismatch

If `CTA_ID` is present and differs, `ctnetlink_del_conntrack` releases the reference and returns `-ENOENT`. No deletion occurs.

### 7.4 Missing entry

If no connection matches T and Z, `nf_conntrack_find_get` returns NULL and the handler returns `-ENOENT`. No deletion occurs.

### 7.5 Native handling of `ENOENT`

In `mnl_nfct_delete_cb`, an `ENOENT` result is treated as "the entry has vanished" and is ignored. The callback still prints the entry. Therefore the native command does not report whether a vanished entry was deleted or whether a same-tuple replacement was deleted.

### 7.6 Object lifetime versus identity

`nf_conntrack_find_get` obtains a reference and re-checks the tuple after incrementing the reference count. This prevents the found object from being freed during the delete. It guarantees safe access to the object that exists at lookup time.

It does not establish that this object is the same instance that was present in the earlier dump. The dump-to-delete window remains. RCU and reference counting solve object lifetime safety; they do not solve connection-instance identity across separate dump and delete operations.

## 8. Error and partial-result semantics

### 8.1 Native command behaviour

- `CT_DELETE` calls `nfct_mnl_dump` with `IPCTNL_MSG_CT_GET` and `NLM_F_DUMP`.
- The dump callback processes one entry at a time.
- Each passing entry triggers a separate `IPCTNL_MSG_CT_DELETE` request with `NLM_F_ACK`.
- `__nfct_mnl_dump` loops on `mnl_socket_recvfrom` until it returns a non-positive value.
- If `mnl_socket_recvfrom` or `mnl_cb_run` returns a negative value, `__nfct_mnl_dump` returns that value.
- `do_command_ct` then calls `exit_error` if `res < 0`.

### 8.2 Per-entry outcomes

- Successful delete: kernel returns 0. The callback prints the entry and increments `counter`.
- `ENOENT`: the callback ignores it, prints the entry, and increments `counter`. This includes both a vanished original entry and a same-tuple replacement deletion.
- Other kernel error: the callback calls `exit_error`, terminating the process. Entries already processed may already have been deleted.
- Userspace filter exclusion: the callback does not print or delete the entry.

### 8.3 Partial results

- Deletion is per-entry and sequential. There is no transaction across the dump.
- If a later entry or later request fails, earlier entries may already have been deleted.
- The command can exit with failure after partial deletion.
- The command can exit successfully after deleting only the entries that existed at dump time.
- The command cannot distinguish, from its exit status and output alone:
  - no matching entry;
  - successful deletion;
  - deletion of a vanished entry;
  - deletion of a same-tuple replacement;
  - partial deletion followed by failure;
  - incomplete enumeration due to a dump receive error.

If the dump receive path returns an error, the process exits with failure, but previously processed entries may already have been deleted. If `mnl_socket_recvfrom` returns 0, the dump loop ends without an explicit application-level check that every matching kernel entry was enumerated.

### 8.4 ACK and netlink semantics

- The dump request uses `NLM_F_DUMP` and has no per-entry ACK.
- Each delete request uses `NLM_F_ACK`.
- Kernel error replies are reported through the netlink callback path and converted to errno.
- `ENOENT` is explicitly suppressed by the userspace callback.

## 9. D-28 implications

Answering only the required questions:

1. Is native `conntrack -D` safe to use as an identity-preserving deletion primitive for D-28?

No. It deletes by tuple and zone. It does not preserve connection-instance identity.

2. Does tuple-only deletion permit same-tuple replacement deletion?

Yes. If the original entry disappears and a replacement entry with the same tuple and zone exists, the later delete request deletes the replacement.

3. What additional protection does `CTA_ID` provide?

When present, the kernel compares the request's ID to the current object's ID after lookup and before deletion. A mismatch prevents deletion and returns `-ENOENT`. This can prevent deletion of a same-tuple replacement in the common case.

4. Does `CTA_ID` provide strict identity uniqueness?

No. The kernel calls it an almost-unique pseudo-ID. It is a 32-bit siphash of pointer and tuple inputs. Object-address reuse, identical inputs, and 32-bit collisions are possible. It is not a generation counter.

5. What failure and partial-result limitations remain?

Native deletion is non-atomic across the dump. It can partially delete before a later failure. `ENOENT` is suppressed and entries are still printed, so the caller cannot distinguish vanished entries, replacements, or successful deletions. Success does not prove that every intended entry was enumerated and deleted.

6. Under what conditions must a D-28 implementation refuse the operation?

A D-28 implementation must refuse when it cannot guarantee exact safe identification of the affected connection. This includes at least:

- when the required conntrack capability is unavailable;
- when the implementation can only identify a connection by tuple and zone;
- when a same-tuple replacement cannot be excluded;
- when dump enumeration or delete acknowledgement is incomplete or uncertain;
- when partial deletion cannot be detected or reported.

## 10. Evidence classification

| Claim | Classification | Source |
|---|---|---|
| OpenWrt package version is 1.4.8-r1 | VERIFIED FROM EXACT SOURCE | `/tmp/openwrt-packages/net/conntrack-tools/Makefile` |
| conntrack-tools archive hash | VERIFIED FROM EXACT SOURCE | `sha256sum` on downloaded archive |
| libnetfilter_conntrack archive hash | VERIFIED FROM EXACT SOURCE | `sha256sum` on downloaded archive |
| Linux 6.12.112 archive hash | VERIFIED FROM EXACT SOURCE | `sha256sum` on downloaded archive |
| No conntrack-tools package patches | VERIFIED FROM EXACT SOURCE | Package directory inspection |
| No libnetfilter_conntrack package patches | VERIFIED FROM EXACT SOURCE | Package directory inspection |
| No OpenWrt kernel patch changes ctnetlink delete or ID | VERIFIED FROM EXACT SOURCE | Search of `target/linux/generic` |
| CT_DELETE dispatch and dump/delete flow | VERIFIED FROM EXACT SOURCE | `src/conntrack.c:3352-3381`, `1970-2022` |
| Parsed dump entry contains `CTA_ID` | VERIFIED FROM EXACT SOURCE | `parse_mnl.c:888`, `996-998` |
| Delete builder does not emit `CTA_ID` | VERIFIED FROM EXACT SOURCE | `build_mnl.c:453-600`, grep for `CTA_ID` |
| Kernel handler validates `CTA_ID` when present | VERIFIED FROM EXACT SOURCE | `nf_conntrack_netlink.c:1628-1635` |
| Kernel deletes by tuple and zone without `CTA_ID` | VERIFIED FROM EXACT SOURCE | `nf_conntrack_netlink.c:1590-1641` |
| `nf_ct_get_id` is almost-unique siphash pseudo-ID | VERIFIED FROM EXACT SOURCE | `nf_conntrack_core.c:478-506` |
| Object lifetime protection does not close identity race | VERIFIED FROM EXACT SOURCE | `nf_conntrack_core.c:700-712`, `818-841` |
| Native command cannot distinguish partial outcomes | VERIFIED FROM EXACT SOURCE | `src/conntrack.c:1970-2022`, `2427-2470`, `3352-3381` |
| Client-visible TCP/UDP socket teardown | UNVERIFIED | No target or isolated test performed |
| Actual same-tuple replacement deletion on target | UNVERIFIED | No target or isolated test performed |
| Netlink dump completeness under load | UNVERIFIED | No test performed |
| Exact conntrack utility availability on target | UNVERIFIED | No target inspection performed |

## 11. Unverified behaviour and limitations

- This task did not run conntrack on a router, in a network namespace, or on target hardware.
- Client-visible behaviour was not measured. The source shows that conntrack deletion removes tracking state and does not send TCP RST or FIN. Whether an application socket closes, times out, or continues is not established by this source analysis.
- The ID collision and object-reuse scenarios are theoretical conclusions based on the implementation. They were not reproduced.
- Netlink dump completeness, truncation, and timeout behaviour were not tested.
- The exact target package installation state was not inspected.

## 12. Final conclusion and smallest remaining owner decision

Conclusion: **CONFIRMED**.

Native `conntrack -D` in conntrack-tools 1.4.8, as packaged by OpenWrt 25.12.6, is not an identity-preserving deletion primitive. Its dump callback parses `CTA_ID` but its delete request builder does not emit `CTA_ID`. The Linux 6.12.112 kernel therefore deletes by tuple and zone. A same-tuple replacement can be deleted, and the command cannot reliably distinguish success, absence, partial deletion, or uncertain enumeration.

M-01 can be closed as a source-verified finding: the native delete path is tuple-only and not safe for exact connection-instance deletion. D-28 and REQ-204 are not satisfied by this evidence.

Smallest remaining owner decision: decide whether D-28 may accept tuple-only conntrack deletion with its documented same-tuple replacement and partial-result limitations, or whether a different identity-preserving mechanism is required. This task does not authorize or design that mechanism.
