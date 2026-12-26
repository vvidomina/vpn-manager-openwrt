# M05-Lab-01 — Isolated ctnetlink Prototype and Race Verification Report

**Task:** M05-Lab-01 — isolated ctnetlink prototype and race verification
**Date:** 2026-12-26
**Status:** EXPERIMENTAL LAB EVIDENCE ONLY — NOT PRODUCTION; M-05 REMAINS OPEN;
**not target-verified; no production integration; no router access.**

This report covers the standalone experimental tool under
`tools/experiments/m05-ctnetlink/`. It evaluates raw `NETLINK_NETFILTER`
conntrack deletion using original/reply tuples, conntrack zone and `CTA_ID`.
It does not modify normative requirements or decisions and does not implement
D-28 or any VPN Manager production behavior.

## 1. Exact baseline and environment

### 1.1 Repository baseline (Windows primary workspace)

| Item | Value |
|---|---|
| Repository | `vvidomina/vpn-manager-openwrt` |
| Branch | `work` |
| Starting `work` / `origin/work` | `fdb11939f96764201623573b92d0ea5cd197e93d` |
| Starting `main` / `origin/main` | `4ce3471c5468049f7b92ef388629e0520783b4af` |
| Protected untracked files | `.wsl_tmp_config`, `task77-documentation-corrections.patch` — never read, staged or modified |

The experimental tool and tests were added in code/test commits:

- `4f3d7cf2f029ee992a22a2e763fb277a16a26e51` — prototype, unit tests, Linux
  namespace harness;
- `05040a19852f8e666b620644c1cdf1cc82b7493b` — namespace harness CLI family
  flag fix; this is the exact code/test commit that produced the recorded test
  results below.

The final documentation commit adds this report, the README and the ROADMAP
status line on top of `05040a1`; its SHA is recorded in the owner final report
and verified on push.

### 1.2 Exact kernel source inspected

| Item | Value |
|---|---|
| Linux source tree | `/tmp/linux-6.12.112` (Makefile: `VERSION = 6`, `PATCHLEVEL = 12`, `SUBLEVEL = 112`) |
| Target platform per task | OpenWrt 25.12.6, Linux 6.12.112, Xiaomi AX3000T (not accessed) |
| Source files inspected | `net/netfilter/nf_conntrack_netlink.c`, `net/netfilter/nf_conntrack_core.c`, `net/netfilter/nfnetlink.c`, `include/net/netfilter/nf_conntrack.h`, `include/net/netfilter/nf_conntrack_zones.h`, `include/uapi/linux/netfilter/nfnetlink_conntrack.h`, `include/uapi/linux/netfilter/nfnetlink.h` |

The source-level findings in §2 are for **Linux 6.12.112 only**. The runtime
observations in §5 were made on a different kernel (WSL2
`6.18.58.1-microsoft-standard-WSL2`); see §1.3 and §10.

### 1.3 WSL2 verification environment

| Item | Observed value |
|---|---|
| Distribution | Ubuntu 24.04.5 LTS (Noble Numbat), WSL2 |
| Runtime kernel | `Linux DESKTOP-4T8NAIC 6.18.58.1-microsoft-standard-WSL2 #1 SMP PREEMPT_DYNAMIC x86_64` |
| Go | `go version go1.27.4 linux/amd64` |
| `nft` | `nftables v1.0.9 (Old Doc Yak #3)` |
| Netfilter config | `/proc/config.gz`: `CONFIG_NETFILTER_NETLINK=y`, `CONFIG_NF_CONNTRACK=y`, `CONFIG_NF_CT_NETLINK=m` |
| Conntrack procfs | `/proc/net/nf_conntrack` present |
| Unprivileged user | `unshare -n true` failed: `Operation not permitted`; `CapEff: 0000000000000000` |
| WSL root | `wsl.exe -u root` has `uid=0`; `unshare -n true` succeeded (`NETNS_ROOT_OK`); isolated namespaces, veth, `ip netns` and `nft` tested |
| Target router | Not contacted; no package, UCI, firewall, routing, DNS or traffic operation on the router |

Capability check result: unprivileged WSL could not create network namespaces;
root inside WSL2 could create and use isolated network namespaces, veth pairs,
`nft` rules and `NETLINK_NETFILTER` conntrack operations. The tests therefore
ran as WSL root, and the integration test skips by design when not root.

**WSL repository note:** the pre-existing WSL clone at
`~/work/vpn-manager-openwrt` was on a stale, diverged `work` commit
`376d4136b1363a179d976374a4cdea06ec0ac2da`; a normal fast-forward update was not
possible. It was left untouched (only its remote refs were fetched). Tests ran
in a temporary Git checkout under `/tmp/m05-wsl-verify` created from the pushed
`work` ref at `05040a19852f8e666b620644c1cdf1cc82b7493b`. No source was edited in
WSL and no reset/force operation was used.

## 2. Source-level CTA_ID analysis

All line references in this section are from Linux 6.12.112.

### 2.1 Source trace

| Function / location | Source lines | Verified behavior |
|---|---|---|
| `ctnetlink_dump_id` — `net/netfilter/nf_conntrack_netlink.c` | 512–522 | Kernel emits `CTA_ID` in dumps as `nla_put_be32(skb, CTA_ID, id)`, where `id = (__force __be32)nf_ct_get_id(ct)`. |
| `ctnetlink_dump_info` / `ctnetlink_fill_info` — same file | 552–560, 571–623 | Each dumped entry includes `CTA_TUPLE_ORIG`, `CTA_TUPLE_REPLY`, top-level `CTA_ZONE` (only when zone is non-default; see `ctnetlink_dump_zone_id`, lines 154–162) and `CTA_ID` via `ctnetlink_dump_info`. |
| `ct_nla_policy[CTA_ID]` — same file | 1545 | `CTA_ID` is `NLA_U32` (four-byte attribute). |
| `ctnetlink_parse_zone` — same file | 1386–1400 | `CTA_ZONE` is parsed as big-endian 16-bit (`ntohs(nla_get_be16(attr))`); absent attribute initializes the zone to the kernel default. |
| `ctnetlink_parse_tuple_zone` / `ctnetlink_parse_tuple_filter` / `ctnetlink_parse_tuple` — same file | 1402–1425, 1439–1497, 1500–1505 | Parses tuple IP/protocol and optional tuple zone. Delete parsing passes the top-level zone; a tuple-local `CTA_TUPLE_ZONE` with a non-default top-level zone is rejected by the source in `ctnetlink_parse_tuple_zone`. |
| `ctnetlink_del_conntrack` — same file | 1590–1641 | Parses top-level `CTA_ZONE`; requires `CTA_TUPLE_ORIG` or `CTA_TUPLE_REPLY` unless `CTA_FILTER` is present (flush path); calls `nf_conntrack_find_get(net, zone, tuple)`; if no entry returns `-ENOENT`; if `cda[CTA_ID]` is present compares `nla_get_be32(cda[CTA_ID])` with `(__force __be32)nf_ct_get_id(ct)` and on mismatch calls `nf_ct_put(ct)` and returns `-ENOENT` without deletion; otherwise calls `nf_ct_delete(ct, ...)` and returns `0`. |
| `ctnl_cb[IPCTNL_MSG_CT_DELETE]` — same file | 3778–3783 | Callback type is `NFNL_CB_MUTEX`, so the netlink receive path holds the per-subsystem `nfnl_lock` while the callback runs. |
| `nfnl_lock` and `NFNL_CB_MUTEX` dispatch — `net/netfilter/nfnetlink.c` | 96–106, 286–305 | `nfnl_lock` is a mutex around the netlink callback; it serializes netlink callbacks, not packet-path conntrack creation/deletion. |
| `nf_ct_get_id` — `net/netfilter/nf_conntrack_core.c` | 474–506 | Comment: “Generate a almost-unique pseudo-id for a given conntrack.” Uses a per-boot random siphash seed and computes a 32-bit result from `(unsigned long)ct`, `ct->master`, `nf_ct_net(ct)`, and a siphash of the original-direction tuple. No generation counter, no zone in the hash, no allocator-independent counter. |
| `nf_ct_key_equal` — same file | 699–714 | Compares tuple, zone, confirmed state and net namespace. The comment explicitly notes: “A conntrack can be recreated with the equal tuple”. |
| `__nf_conntrack_find_get` / `nf_conntrack_find_get` — same file | 788–812, 817–841 | Finds by tuple and zone under RCU read lock, takes a refcount on the candidate, rechecks the key, then releases RCU. The returned `ct` reference is held across the later ID check and delete. |
| `nf_ct_delete` — same file | 658–697 | Sets `IPS_DYING_BIT` with `test_and_set_bit` and returns `false` if already dying; otherwise removes the entry from the conntrack hash lists and drops references. Removal from lists uses per-bucket locks in `__nf_ct_delete_from_lists` (lines 616–641); those locks do not cover lookup or ID comparison. |
| `nf_ct_destroy` / `nf_conntrack_free` — same file | 588–614, 1685–1710 | Last reference drop calls `nf_ct_destroy`, which calls `nf_conntrack_free`; `nf_conntrack_free` calls `kmem_cache_free(nf_conntrack_cachep, ct)` directly. |
| `nf_conntrack_cachep` creation — same file | 2638–2642 | Cache created with `SLAB_TYPESAFE_BY_RCU | SLAB_HWCACHE_ALIGN`, no constructor. |
| `__nf_conntrack_alloc` — same file | 1621–1673 | Allocates with `kmem_cache_alloc(nf_conntrack_cachep, gfp)`; comment says not to use `kmem_cache_zalloc()` because the cache uses `SLAB_TYPESAFE_BY_RCU`. |

### 2.2 CTA_ID generation and matching

From `nf_ct_get_id` (`nf_conntrack_core.c:487–505`):

```c
/* Generate a almost-unique pseudo-id for a given conntrack. ... */
u32 nf_ct_get_id(const struct nf_conn *ct)
{
        ...
        a = (unsigned long)ct;
        b = (unsigned long)ct->master;
        c = (unsigned long)nf_ct_net(ct);
        d = (unsigned long)siphash(&ct->tuplehash[IP_CT_DIR_ORIGINAL].tuple,
                                   sizeof(ct->tuplehash[IP_CT_DIR_ORIGINAL].tuple),
                                   &ct_id_seed);
        ...
        return siphash_4u64((u64)a, (u64)b, (u64)c, (u64)d, &ct_id_seed);
}
```

The ID is therefore a 32-bit hash, not a monotonic or per-object generation
counter. The source comment calls it an “almost-unique pseudo-id”; it does not
claim uniqueness. The hash inputs include the `nf_conn` object address; the
zone is not an input. Two different connections with the same original tuple
and same net namespace receive the same ID if the allocator reuses the same
`nf_conn` address (with the same `master` pointer, normally NULL). A 32-bit
hash collision is also theoretically possible even without address reuse.

### 2.3 Deletion and lock atomicity

`ctnetlink_del_conntrack` does the following:

1. parses zone and one tuple (`CTA_TUPLE_ORIG` preferred; reply fallback);
2. `nf_conntrack_find_get` finds the current entry by tuple+zone and returns a
   referenced `ct`;
3. if `CTA_ID` is present, compares it with the current `nf_ct_get_id(ct)`; a
   mismatch returns `-ENOENT` and does not delete;
4. calls `nf_ct_delete(ct, ...)` and returns `0`.

The netlink callback is under `NFNL_CB_MUTEX` (`nfnl_lock`), so netlink delete
requests are serialized with other netlink callbacks. This mutex does **not**
serialize against packet-path conntrack creation/deletion. `nf_conntrack_find_get`
returns a referenced pointer after releasing its RCU read lock; the ID compare and
`nf_ct_delete` are not protected by a single conntrack hash lock or any lock that
prevents packet-path replacement. The delete path also ignores the boolean
return value of `nf_ct_delete` (`ctnetlink_del_conntrack` returns `0` even if
`nf_ct_delete` reports that the entry was already dying), so a successful ACK
alone is not proof that this request performed the unlink; read-back is needed.

Source-level implication: if the lookup finds a replacement entry whose tuple and
zone match and whose `nf_ct_get_id` equals the stale captured ID, the kernel
cannot distinguish it from the original and will delete the replacement. No
kernel source in 6.12.112 establishes a strict generation or uniqueness guarantee
for `CTA_ID`. Any claim that `CTA_ID` provides strict identity protection is
**UNVERIFIED** and contradicted by the runtime observation in §5–§7.

### 2.4 Default-zone dump behavior

`ctnetlink_dump_zone_id` (`nf_conntrack_netlink.c:154–162`) returns without
emitting an attribute when `zone->id == NF_CT_DEFAULT_ZONE_ID` or the direction
does not match. Therefore dumps of default-zone (zone 0) entries omit top-level
`CTA_ZONE`. The strict prototype treats a missing top-level `CTA_ZONE` as
missing identity and refuses deletion from that dump identity rather than
silently inventing zone 0. The namespace tests use non-default zone 7, which
emits `CTA_ZONE` and is parsed and sent by the prototype.

## 3. Prototype architecture

Location: `tools/experiments/m05-ctnetlink/` — standalone module `m05ctnetlink`,
no imports from VPN Manager production packages, no production dependency, no
registration in `vpnmand`, no package manifest changes.

| File | Role |
|---|---|
| `protocol.go` | Linux UAPI constants; IPv4 tuple and identity types; `ValidateIdentity`; exact identity and tuple-zone comparison |
| `message.go` | Netlink header/nfgenmsg/NLA encoding; dump/delete request builders; netlink datagram parser; dump entry parser; strict nested attribute validation |
| `client.go` | `Transport` interface; delete workflow; refusal handling; read-back evaluation; `DeleteReport` |
| `ack.go` | `NLMSG_ERROR`/`nlmsgerr` ACK parser and errno text |
| `netlink_linux.go` | Real raw `AF_NETLINK`/`NETLINK_NETFILTER` socket, bind, timeout, send/receive, ACK loop, dump loop |
| `netlink_other.go` | Non-Linux build stub that returns “supported only on Linux” |
| `main.go` | Experimental CLI `dump` and `delete` with JSON/text output and exit codes |
| `main_test.go` | Unit tests with fake transport and synthetic malformed messages |
| `integration_test.go` | Linux root namespace harness, scenarios A–J and repeated runs |
| `README.md` | Tool usage, safety boundaries, test commands and limitations |

### 3.1 Protocol construction

- Dump request: `nlmsg_type = (NFNL_SUBSYS_CTNETLINK << 8) | IPCTNL_MSG_CT_GET`
  (`0x101`), flags `NLM_F_REQUEST | NLM_F_DUMP`, `nfgenmsg` family `AF_INET`,
  version `0`, `res_id = 0`; no attributes.
- Delete request: `nlmsg_type = (NFNL_SUBSYS_CTNETLINK << 8) | IPCTNL_MSG_CT_DELETE`
  (`0x102`), flags `NLM_F_REQUEST | NLM_F_ACK`; `nfgenmsg` family and IPv4
  attributes:
  - `CTA_TUPLE_ORIG` nested `{ CTA_TUPLE_IP { CTA_IP_V4_SRC, CTA_IP_V4_DST },
    CTA_TUPLE_PROTO { CTA_PROTO_NUM, CTA_PROTO_SRC_PORT, CTA_PROTO_DST_PORT } }`;
  - `CTA_TUPLE_REPLY` with the same structure;
  - `CTA_ZONE` as big-endian u16;
  - `CTA_ID` as big-endian u32.
- The delete builder never emits `CTA_FILTER`, never emits a flush/delete-all
  message and never falls back to tuple-only deletion. `BuildDeleteRequest`
  calls `ValidateIdentity` first.
- Validation requires IPv4 family, both tuples present with valid IPv4 addresses,
  TCP or UDP, non-zero ports for both tuples, matching protocol, explicit zone
  presence and explicit `CTA_ID` presence. Zone 0 and ID 0 are valid only when
  explicitly present; absence is not treated as zero.

### 3.2 Delete workflow and safety

1. Validate identity; if invalid, return `RefusalError` before opening a socket
   or sending anything. The CLI exits `64` and prints `refused: ...`.
2. Default is dry-run: print the plan and return `outcome=dry-run`; unit test
   `TestDryRunAndRefusalNeverSend` and integration scenarios A/B verify no state
   change.
3. Only with the explicit test-only flag `-apply-test-delete`, build and send
   the targeted delete request.
4. Parse the kernel ACK (`NLMSG_ERROR`) and record exact errno and error text.
5. Read back with a fresh dump; report whether the exact identity is still
   present, whether the tuple+zone still exists, and IDs of same-tuple/zone
   entries. `outcome=deleted` requires both ACK success and exact identity absent.
6. If ACK succeeded but read-back finds the exact identity, outcome is
   `verification-failed` (exit `3`). If ACK failed, outcome is `ack-error`
   (exit `2`) and read-back is still reported. Transport/read-back failures are
   reported as `transport-error`/`readback-error` (exit `3`).

No broad delete, flush, polling loop, monitoring or background service exists in
the prototype. Read-back is a single dump after one targeted delete.

### 3.3 Unit test coverage (10 test functions, 30 subtests)

- delete request layout (exact header, flags, family, four attributes, no
  filter), dump request layout;
- entry parse round-trip including zone and `CTA_ID`, plus preservation of
  missing zone/`CTA_ID` and refusal by validation;
- 17 malformed/unsupported payload subtests: empty/short message, missing
  orig/reply, unsupported family/version, truncated/duplicate attributes, bad
  zone/ID length, missing tuple IP, bad port length, IPv6 tuple, ICMP protocol,
  mismatched protocols;
- 8 validation refusal subtests: missing zone, missing ID, bad family, IPv6
  source, zero port, missing reply, invalid protocol, mismatched protocol;
- dry-run and refusal never touch the transport;
- ACK parsing for success, `-ENOENT`, short payload and positive error value;
- 5 delete workflow subtests: success with surviving replacement, verification
  failure, ACK error preserving replacement, transport error with read-back,
  read-back error;
- read-back exact/tuple/zone semantics and netlink datagram parsing (multi-message
  and malformed).

These unit tests ran on Windows Go 1.27.4 and WSL Go 1.27.4; all passed.

## 4. Namespace setup and isolation

The integration test (`TestNamespaceScenarios`) requires Linux root with
`CAP_SYS_ADMIN`/`CAP_NET_ADMIN`; it skips when not root. It was executed in
WSL2 as root against the temporary Git checkout at `05040a1`.

Setup for each run:

- Four freshly created network namespaces: fresh names `m05r<pid>` (router),
  `m05a<pid>` (client A), `m05b<pid>` (client B), `m05s<pid>` (server). If a
  name already exists, setup fails without deleting it.
- Three veth pairs in the private `10.201.0.0/16` topology:
  - client A `10.201.1.2/24` — router `10.201.1.1/24`;
  - client B `10.201.2.2/24` — router `10.201.2.1/24`;
  - server `10.201.3.2/24` — router `10.201.3.1/24`.
- Default routes only inside client A, client B and server namespaces via the
  corresponding router address; router IPv4 forwarding enabled only inside the
  router namespace.
- Router `nft` table `ip m05lab`, prerouting raw chain with
  `ct zone set 7`; this is why all test conntrack entries carry non-default zone
  `7` and `CTA_ZONE` in dumps.
- Traffic generation: helper subprocesses re-execute the test binary inside
  client/server namespaces (`TestTrafficHelper`): a UDP server on
  `10.201.3.2:45000`, a TCP server on `10.201.3.2:45100`, TCP and UDP clients
  bound to fixed source ports in client A, and one UDP client in client B.
  UDP clients receive `send` commands over stdin and hold their sockets open.
- No host network namespace is used for test traffic; no NAT, external interface
  or internet route exists in the created namespaces. The host namespace is only
  used to create/move the veth pairs and delete the namespaces afterwards.
- Cleanup kills helper processes and runs `ip netns del` for all four namespaces.

Commands executed for the recorded run (WSL root, temporary checkout):

```sh
cd /tmp/m05-wsl-verify/tools/experiments/m05-ctnetlink
go test -count=1 -run "^TestNamespaceScenarios$" -v -timeout 8m .
go test -count=1 -timeout 8m ./...
go test -race -count=1 -run "TestBuild|TestParse|TestValidation|TestDryRun|TestDelete|TestEvaluate" ./...
go vet ./...
gofmt -l .
```

Observed tool versions and commands used in WSL: `go1.27.4 linux/amd64`,
`iproute2` (`ip netns`), `nftables v1.0.9`; kernel `6.18.58.1-microsoft-standard-WSL2`.
Namespace names/links from the verbose run: `m05r595`, `m05a595`, `m05b595`,
`m05s595`; links `ca595`, `ra595`, `cb595`, `rb595`, `cs595`, `rs595` (the
previous harness run showed analogous names with PID 609).

## 5. Every test scenario and result

Recorded verbose run at code commit `05040a1`:

| Scenario | Action | Result | Evidence from run |
|---|---|---|---|
| A — basic TCP | Create TCP connection; dump/capture orig/reply tuple, zone and `CTA_ID`; dry-run; delete with all identity fields; read-back | **PASS** | Captured: `orig=[10.201.1.2:43100 -> 10.201.3.2:45100 (tcp)] reply=[10.201.3.2:45100 -> 10.201.1.2:43100 (tcp)] zone=7 id=830381606`. Dry-run sent nothing and state stayed present. Apply deleted entry; ACK success; read-back exact absent; endpoint helper processes still alive. |
| B — basic UDP | Create UDP entry; dry-run; targeted delete; read-back | **PASS** | Dry-run code 0, `applied=false`; apply deleted entry; ACK success; read-back exact absent and tuple absent. |
| C — unrelated connection | Two isolated clients (client A and client B namespaces) create entries; delete A; check B | **PASS** | A deleted; unrelated B remained present and was then cleaned up. |
| D — entry disappears before delete | Enumerate entry; remove with exact targeted delete; issue stale delete with old identity | **PASS** | Stale delete ACK error `errno=-2 (no such file or directory)`; read-back exact absent; entry did not reappear. Repeated 20 times as part of J: all 20 returned `-ENOENT`. |
| E — tuple replacement (single) | Enumerate old UDP entry; remove it; create replacement with same tuple and zone; stale delete using old `CTA_ID` | **Observed mismatch case** | `old_id=265249959 new_id=1638842956 id_equal=false stale_errno=-2 stale_success=false replacement_survived=true replacement_deleted=false anomaly=""`. Replacement survived and old stale delete returned `-ENOENT`. |
| F — CTA_ID mismatch | Deliberately wrong `CTA_ID = entry.ID ^ 0xffffffff`; delete; check entry | **PASS** | ACK error `-2` (`-ENOENT`); entry remained present; then exact delete cleaned it. Repeated 20 times in J: 20/20 refused, entry preserved each time. |
| G — partial failure | Enumerate two entries; delete first successfully; attempt second delete with wrong ID and record state | **PASS (partial completion observed)** | First entry deleted (`outcome=deleted`, exact absent); second delete ACK error `-2`; first entry was not restored, second entry remained present. Irreversible partial completion: 1 deleted, 1 preserved after failure. |
| H — missing attributes | Remove zone or `CTA_ID` from a valid captured identity; invoke delete | **PASS** | Missing zone: exit 64, `refused: missing conntrack zone: CTA_ZONE is required`; missing ID: exit 64, `refused: missing CTA_ID: target identity is required`; entry remained unchanged. No request sent (validation precedes socket open; unit fake transport confirms zero calls). |
| I — malformed input | Malformed IP, unsupported family, invalid protocol, invalid port, missing orig/reply address, out-of-range zone | **PASS** | 7/7 inputs exited 64 with `refused`; entry unchanged. Unit tests additionally cover malformed dump tuple/attribute payloads. |
| J — repeated runs | Repeat replacement (200), disappearance (20) and wrong-ID (20) scenarios | **Completed; race reproduced** | `J_D attempts=20 enoent=20 other=0`; `J_E attempts=200 id_equal=27 id_diff=173 stale_success=27 stale_enoent=173 replacement_deleted=27 replacement_survived=173`; `J_F attempts=20 wrong_id_enoent=20 unexpected=0`. First equal-ID case: `old=1912566815 new=1912566815 stale_success=true replacement_deleted=true`. |

No scenario was skipped in the root WSL2 run. The integration test skips when run
non-root (by design); all unit tests pass on Windows and WSL. No scenario failed.

### 5.1 Checks and test counts

| Check | Result |
|---|---|
| `go test -count=1 -timeout 8m ./...` in WSL root | PASS (`ok m05ctnetlink 16.703s`) |
| Verbose `TestNamespaceScenarios` | PASS: parent + 10 subtests (A–J), 16.73s |
| Unit tests on Windows Go 1.27.4 | PASS: 10 test functions, 30 subtests |
| Unit tests on WSL Go 1.27.4 | PASS: same 10 functions, 30 subtests |
| Unit race run (`go test -race ...`) | PASS (`ok m05ctnetlink 1.031s`) |
| `go vet ./...` | PASS (no output) |
| `gofmt -l .` | PASS (no files listed) |
| `git diff --check` | PASS in Windows workspace (no whitespace errors) |

Repeated attempts: 200 replacement attempts, 20 disappearance attempts and
20 wrong-ID attempts (240 total repeated iterations), plus the single scenario
examples. The replacement loop slept 5 ms between exact deletion of the old entry
and sending the datagram that creates the replacement.

## 6. Exact race findings

1. **Kernel check works when IDs differ.** In 173/200 replacement attempts the
   replacement received a different `CTA_ID`; the stale delete returned
   `-ENOENT` (errno `-2`) and the replacement survived. This confirms the
   `CTA_ID` comparison rejects a mismatching replacement in the tested kernel.
2. **Stale ID can match the replacement.** In 27/200 replacement attempts
   (13.5% of the recorded run) the old and new entries had the **same**
   `CTA_ID`; the stale delete returned ACK success and read-back showed the
   replacement gone. The first such case logged:
   `old=1912566815 new=1912566815 stale_success=true replacement_deleted=true`.
3. **Source mechanism explains the result.** `nf_ct_get_id` hashes the `nf_conn`
   object address, `master`, net namespace and original tuple. The conntrack
   cache uses `SLAB_TYPESAFE_BY_RCU`, allocates without zeroing and frees with
   `kmem_cache_free`. When the freed object is reused for the replacement (same
   tuple, same net, same master), the address-derived hash is identical. The
   kernel has no generation counter in `CTA_ID`; a 32-bit hash collision is also
   theoretically possible independently of address reuse.
4. **No single lock makes the operation atomic with the packet path.** The
   `nfnl_lock` mutex serializes netlink callbacks. Packet-path conntrack
   creation can create a replacement after the old entry is removed. The
   tuple/zone lookup, ID compare and `nf_ct_delete` are not one atomic
   compare-and-unlink operation under a conntrack lock; additionally,
   `ctnetlink_del_conntrack` ignores `nf_ct_delete`'s boolean return and can
   return ACK success for an entry already dying. Read-back helps report the
   resulting state but cannot prevent deletion of a replacement.
5. **No stale-pointer deletion was observed separately.** The discovered issue is
   stale-**identity** matching: the kernel looks up the replacement and deletes
   it because its `CTA_ID` equals the captured old ID. This is sufficient to
   violate exact affected-entry deletion even without a stale pointer.
6. **Repeated successful attempts do not prove safety.** The 173 protected
   attempts do not establish absence of the race; the 27 observed deletions
   establish its existence under these conditions.

Limitations on these findings: they are on WSL2 kernel
`6.18.58.1-microsoft-standard-WSL2` (not target Linux 6.12.112), with a
non-default conntrack zone, a synthetic veth topology and a 5 ms replacement
delay. The exact rate is not a general probability; it depends on slab reuse and
scheduling. The 6.12.112 source establishes the same mechanism (address-based
32-bit hash, no generation, SLAB object reuse), but target-rate and target
behavior are NOT TESTED.

## 7. Whether tuple replacement can be deleted by stale identity

**Yes.** A replacement entry that reuses the same tuple and zone can be deleted
by a delete request carrying the old entry's captured `CTA_ID`, when the
replacement receives the same `CTA_ID`. In the recorded 200-attempt loop the
stale identity deleted the replacement in **27 attempts**. When the ID differed
(173 attempts), the replacement survived and the kernel returned `-ENOENT`.

Consequently `CTA_ID` does **not** provide a strict guarantee against stale
enumeration deleting a replacement connection. It is a probabilistic mismatch
filter, not an identity generation.

## 8. Whether the result is deterministic or probabilistic

The result is **not deterministic in general**. The test cannot force the Linux
slab allocator to hand the replacement the exact same `nf_conn` address on a
chosen iteration; address reuse depends on allocator state, CPU/timing and RCU
lifetime. The observed 27/200 rate is empirical evidence of the probabilistic
ABA risk under this environment; it is not a fixed probability and does not
prove the target rate.

What the test **does** prove:

- the kernel source's `CTA_ID` is computed from the object address and tuple
  (not a generation counter);
- an actual replacement was deleted by stale identity in this environment;
- repeating successful protections (173) cannot be used to claim absence of the
  race.

What the test **does not** prove:

- that the target Linux 6.12.112 will show the same rate;
- that a deterministic ABA can be forced on every run;
- that avoiding address reuse or using another allocator state would make
  `CTA_ID` safe—it would still remain a 32-bit hash with no generation guarantee.

## 9. Partial-failure behavior

Scenario G demonstrates partial completion across a planned set of targeted
deletions:

1. Entry 1 was deleted with a valid exact identity: ACK success and read-back
   exact absent.
2. Entry 2 was then targeted with a deliberately wrong `CTA_ID`: kernel ACK
   returned `-2` (`no such file or directory`); read-back showed entry 2 still
   present.
3. Entry 1 remained deleted; no rollback restored it.

Thus a sequence of deletions is not atomic across entries, and a later failure
leaves earlier deletions irreversibly applied. The prototype itself deletes only
one explicitly supplied identity per invocation (no batch/flush); the test
observes the same loss of all-or-nothing behavior when two single-entry
operations are sequenced. Within one delete request, source inspection shows
the ID mismatch check prevents deletion on that entry, but a concurrent
disappearance can yield `-ENOENT`; a concurrent already-dying entry can yield ACK
success due to the ignored `nf_ct_delete` return, so ACK alone is insufficient
and read-back is required. Read-back reports state but cannot restore a deleted
entry or NAT binding. A production transaction layer would still have to treat
these deletions as irreversible, reflected in the D-28/REQ-204 whole-mutation
refusal boundary.

## 10. Limitations and untested behavior

- **Kernel version mismatch:** source verification is exact Linux 6.12.112;
  runtime tests ran on WSL2 `6.18.58.1-microsoft-standard-WSL2` with Microsoft
  patches. Target compatibility and target race rate are NOT TESTED.
- **No AX3000T access:** no router operation, package, firewall, UCI, routing,
  DNS, service or household traffic test was performed. No target verification
  or production readiness is claimed.
- **Protocols/families:** only IPv4 TCP and UDP; IPv6, ICMP and other protocols
  are refused. NAT, expectations, helpers, labels, offload flags, mark/status
  filters and multiple zones beyond zone 7 were not tested.
- **Default zone:** the kernel omits `CTA_ZONE` for default-zone entries in
  dumps. The strict prototype refuses such dump identities; default-zone
  namespace deletion was not tested. Explicit CLI `-zone 0` was not exercised
  against a default-zone namespace entry.
- **Replacement forcing:** exact slab address reuse cannot be deterministically
  forced; results are allocator/timing-dependent. The tested loop used a 5 ms
  delay, one tuple shape, a synthetic veth path, and WSL2 CPU scheduling.
- **No endpoint teardown measurement:** the test only verified conntrack entry
  deletion and read-back. It did not measure application session closure, socket
  closure, client-visible TCP/UDP failure, TCP RST/FIN or QUIC
  `CONNECTION_CLOSE`. In scenario A the TCP helper processes were still alive
  after conntrack deletion, but that is not an endpoint-teardown test.
- **No broad concurrency stress:** no high-rate parallel netlink deletes,
  multi-netlink batches, simultaneous packet-path deletion, zone/NAT edge cases or
  RCU pressure tests were run beyond the repeated sequential replacement loop.
- **Scope exclusions:** the prototype does not solve MAC-to-all-IPv4
  attribution, affected-flow determination, transaction ordering, rollback of
  irreversible deletions, complete policy mutation or target behavior.
- **WSL source not edited:** existing WSL clone remained on diverged `376d413`;
  tests used a temporary Git checkout at exact pushed SHA and removed it after
  verification. No code or tests were run in the Windows host network namespace.

No scenarios failed or were skipped in the recorded root WSL2 run. Non-root
integration execution skips with an explicit message; target scenarios and
AX3000T remain NOT TESTED.

## 11. Implications for D-28 and REQ-204

D-28/REQ-204 are unchanged by this lab. The termination object remains the
affected existing conntrack entry as established in
`analysis/212-task212-r2-correction-d28-xray-tachyon-api.md`; endpoint-level TCP
RST/FIN/QUIC `CONNECTION_CLOSE` is not an additional D-28 requirement. The
prototype measured only conntrack entry deletion and read-back; it does not
establish application session closure, socket closure or client-visible failure.

The critical implication is stricter than “read-back verifies deletion”:
if exact affected-flow identification and termination cannot be guaranteed, the
whole policy mutation must be refused without applying or persisting a new
policy. `CTA_ID` compare-and-delete cannot guarantee that only the enumerated
entry is deleted because a replacement with the same tuple and zone can receive
the same stale ID and be deleted (27/200 observed). A successful read-back after
that event would only confirm that *an* entry with that identity is gone; it
cannot tell whether the replacement was destroyed. A later failure after earlier
deletions is irreversible (§9). Therefore this mechanism cannot currently
support a claim that D-28's exact termination requirement is safely met.

The lab does not close M-05, does not make TV-05 tested, does not authorize
production implementation, and does not change any normative requirement or
decision.

## 12. Recommendation: continue, redesign or reject

**Recommendation: REJECT `CTA_ID` compare-and-delete as a strict
identity-preserving D-28 termination mechanism in its current form.**

Reasons:

1. `CTA_ID` is a 32-bit address/tuple siphash pseudo-ID, not a generation
   counter (`nf_conntrack_core.c:474–506`); source does not establish strict
   uniqueness.
2. The experimental test observed stale identity deleting a replacement in
   27/200 attempts when the allocator reused the conntrack object address for
   the same tuple/zone.
3. Read-back verification reports what happened after an irreversible deletion;
   it cannot prevent replacement deletion or restore prior state.
4. `nf_ct_delete` return is ignored by the delete callback, so netlink ACK
   success alone is not proof of this request's unlink.

Do not continue this mechanism as a production D-28 implementation. Any redesign
would need a strictly non-reused per-entry handle or generation, or an atomic
kernel-side snapshot/compare-delete mechanism whose safety is source-proven and
tested under the target kernel; no such guarantee is established here. Until the
owner decides whether any alternative can meet D-28, the safe behavior remains
whole-mutation refusal when exact safe identification/termination cannot be
guaranteed. M-05 remains **OPEN**; no target compatibility, production readiness
or D-28 completion is claimed.
