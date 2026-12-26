# M05-Lab-01 — isolated ctnetlink prototype (EXPERIMENTAL, NOT PRODUCTION)

This directory contains a standalone experimental prototype for Task M05-Lab-01.
It evaluates whether Linux conntrack entries can be deleted with a targeted raw
`NETLINK_NETFILTER` request carrying both tuples, conntrack zone and `CTA_ID`.

It is **not** production code. It is not imported by `vpnmand`, does not register
an API or ubus object, and adds no production dependency. It is not a D-28
implementation and does not establish target compatibility.

Read the full evidence and conclusions in
`analysis/m05-lab-01-ctnetlink-prototype-report.md`.

## What the prototype does

- `dump` sends a read-only `IPCTNL_MSG_CT_GET` dump request and parses IPv4
  TCP/UDP entries: original tuple, reply tuple, top-level `CTA_ZONE` when
  present and `CTA_ID` when present.
- `delete` accepts an explicit identity (both tuples, protocol, zone and
  `CTA_ID`) and validates it before any socket operation. Missing, malformed or
  unsupported identity fields are refused. There is no tuple-only fallback.
- The delete request always contains `CTA_TUPLE_ORIG`, `CTA_TUPLE_REPLY`,
  `CTA_ZONE` and `CTA_ID`. It never sends a filter/flush request.
- `delete` is dry-run by default. Actual deletion requires the explicit test-only
  option `-apply-test-delete`.
- After a sent delete, the prototype performs a read-back dump and reports the
  kernel netlink ACK/error and whether the exact identity is still present.
- It does not implement broad deletion, flush, polling, monitoring, background
  services, transaction rollback or production policy integration.

IPv4 TCP and UDP only. IPv6, ICMP and other protocols are refused for delete and
rejected by the parser. The prototype uses only the Go standard library and raw
Linux netlink operations; it does not use `libnetfilter_conntrack` or the
`conntrack` CLI.

## Files

| File | Purpose |
|---|---|
| `protocol.go` | Constants, `Tuple`/`Identity`, validation and exact identity comparison |
| `message.go` | Netlink/NLA encoding and decoding for dump and delete messages |
| `client.go` | Transport boundary, delete workflow, dry-run and read-back evaluation |
| `ack.go` | `NLMSG_ERROR` ACK parsing and errno text |
| `netlink_linux.go` | Raw Linux `AF_NETLINK`/`NETLINK_NETFILTER` socket transport |
| `netlink_other.go` | Non-Linux build stub that refuses operation |
| `main.go` | Experimental CLI (`dump`, `delete`) |
| `main_test.go` | Unit tests with a fake transport; runnable on Windows and Linux |
| `integration_test.go` | Linux namespace integration tests (root in WSL2) |

## Build

From this directory:

```sh
go build -o /tmp/m05-ctnetlink .
```

## CLI usage

Read-only dump:

```sh
m05-ctnetlink dump -family 4
m05-ctnetlink dump -family 4 -json
```

Delete identity (dry-run by default; prints the plan and sends nothing):

```sh
m05-ctnetlink delete -family 4 -proto udp \
  -orig-src 10.201.1.2 -orig-sport 43101 -orig-dst 10.201.3.2 -orig-dport 45000 \
  -reply-src 10.201.3.2 -reply-sport 45000 -reply-dst 10.201.1.2 -reply-dport 43101 \
  -zone 7 -id 123456789
```

Actual deletion, in an isolated test namespace only:

```sh
# Add -apply-test-delete only for an authorized isolated lab test.
m05-ctnetlink delete ... -apply-test-delete -json
```

The `-family` CLI value must be `4`. `-zone` and `-id` are mandatory, including
when their value is `0`; omitting either flag is refused.

Exit codes:

| Code | Meaning |
|---|---|
| `0` | Dump success, dry-run, or delete ACK success with exact identity absent |
| `1` | Other/unexpected error |
| `2` | Kernel delete ACK error (for example `-ENOENT`, errno `-2`) |
| `3` | Verification failure, read-back error or transport error |
| `64` | Usage or validation refusal (no request sent) |

`-json` prints the parsed report; a validation refusal writes `refused: ...` to
stderr and sends no netlink request.

## Tests

Unit tests (no root or namespaces required):

```sh
go test -count=1 -run "TestBuild|TestParse|TestValidation|TestDryRun|TestDelete|TestEvaluate" -v .
go vet ./...
gofmt -l .
```

Namespace integration tests (Linux, root/CAP_SYS_ADMIN + CAP_NET_ADMIN, `ip`,
`nft`, `go`; designed for WSL2 Ubuntu 24.04):

```sh
# Non-root runs skip TestNamespaceScenarios.
go test -count=1 -run "TestNamespaceScenarios" -v -timeout 8m .
# Full package test as root:
go test -count=1 -timeout 8m ./...
```

The integration test creates four fresh network namespaces (`router`, `clientA`,
`clientB`, `server`), a private `10.201.0.0/16` veth topology, a router-local
`nft` rule `ct zone set 7` in prerouting raw, and helper processes that generate
real TCP/UDP traffic only inside those namespaces. It removes the namespaces and
helper processes on cleanup. It never uses the host network namespace for test
traffic.

Scenarios:

- **A** basic TCP entry;
- **B** basic UDP entry;
- **C** unrelated second client entry survives;
- **D** entry disappears before delete (`-ENOENT`);
- **E** same-tuple replacement with stale `CTA_ID`;
- **F** deliberately wrong `CTA_ID` refused, entry preserved;
- **G** sequential partial failure (first delete succeeds, later delete fails);
- **H** missing zone or `CTA_ID` refused before send;
- **I** malformed/unsupported input refused before send;
- **J** repeated attempts (200 stale-replacement attempts, 20 disappearance
  attempts, 20 wrong-ID attempts in the recorded run).

All test traffic uses non-default zone `7`. The Linux 6.12.112 kernel omits
top-level `CTA_ZONE` from dumps when the zone is the default zone (`0`);
the strict prototype treats a dump entry without `CTA_ZONE` as missing zone and
refuses deletion from that incomplete identity. Explicit CLI `-zone 0` is
accepted when an operator supplies it deliberately, but the default-zone dump
round-trip is not covered by the namespace tests.

## Key result

The recorded run on WSL2 kernel `6.18.58.1-microsoft-standard-WSL2` showed that
`CTA_ID` is not a strict generation counter. In 27 of 200 same-tuple replacement
attempts, the old and new entry produced the same `CTA_ID`; the stale delete
succeeded and deleted the replacement entry. In the other 173 attempts the
`CTA_ID` differed, the kernel returned `-ENOENT`, and the replacement survived.
This proves that stale identity can delete a replacement on the tested kernel;
it does not prove that repeated successful attempts eliminate the race.

CTA_ID compare-and-delete is therefore **rejected as a strict identity guarantee
for D-28** in its current form. Details, source traces, exact outputs and
limitations are in `analysis/m05-lab-01-ctnetlink-prototype-report.md`.
