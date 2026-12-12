# Overnight VPN tunnel integration test runner

Test-only tooling for Phase 4. It observes the installed VPN Manager on the
Xiaomi AX3000T, sends real HTTPS traffic through a test-only loopback SOCKS
endpoint, and writes a sanitized evidence package for independent review.

It is not a product feature. It adds no daemon, no service, no timer and no
supervisor. It never starts, stops or restarts VPN Manager or Xray, and it never
changes router configuration.

## 1. Requirements

- WSL2 Ubuntu 24.04 with Python 3.12 (standard library only).
- `curl` with SOCKS5 support (`--socks5-hostname`, SOCKS5h). Ubuntu 24.04 ships it.
- SSH access to the router through the approved path. The runner calls the `ssh`
  binary; it does not store credentials.
- An installed Test Build and a running `vpnmand`.
- A test-only SOCKS5 inbound on the router loopback, owned by the managed Xray
  process. See section 3.

## 2. Files

| Path | Purpose |
|---|---|
| `tools/overnight/vpmon.py` | entry point |
| `tools/overnight/vpmon/` | runner package |
| `tools/overnight/tests/` | host tests (no router, no provider, no network) |
| `tools/overnight/test.sh` | runs the host tests |
| `tools/overnight/router-api-check.sh` | read-only API/ACL check, runs on the router |

## 3. Test inbound architecture and the open decision

The production compiler emits `"inbounds": []` by design: Phase 4 has no
client entry point, and system-wide interception belongs to Phase 6. A running
Xray process, an open port and an Observatory probe therefore prove nothing
about tunnel egress.

A real probe needs one loopback SOCKS inbound inside the managed Xray process.
The only safe way to attach it is a test-only overlay that keeps
`ProcessManager` as the single owner of the one Xray process. That needs a
product seam and an owner decision; it is **not implemented** and the runner
does not fake it.

Until the decision exists, `preflight` and `run` stop with `ok: false` and the
exact failed checks. The runner never substitutes a host-side proxy, a second
Xray process or an Observatory probe for the missing inbound.

When the approved overlay exists, the operator creates the local forward in
WSL2 and the runner verifies both ends:

```sh
ssh -N -L 127.0.0.1:1080:127.0.0.1:1080 root@192.168.1.1
```

The runner then checks that the router listener on that port belongs to the PID
reported by `vpnmanager.status.process.pid`. A listener with another owner is
refused.

## 4. Commands

```sh
# 1. Check the environment and write baseline.json
python3 tools/overnight/vpmon.py preflight \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --out ~/vpm-overnight

# 2. Run until Ctrl+C
python3 tools/overnight/vpmon.py run \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --out ~/vpm-overnight

# 3. Scan an existing evidence directory again
python3 tools/overnight/vpmon.py verify --out ~/vpm-overnight

# 4. Narrow cleanup of marked test objects (dry run, then --yes)
python3 tools/overnight/vpmon.py cleanup --out ~/vpm-overnight
```

Options (all commands accept the common ones):

| Option | Default | Meaning |
|---|---|---|
| `--ssh-target` | `ax3000t` | SSH host or alias |
| `--ssh` | `ssh` | SSH client binary |
| `--out` | `overnight-evidence` | evidence directory |
| `--socks` | `127.0.0.1:1080` | loopback SOCKS5 endpoint; a non-loopback host is refused |
| `--endpoint` | `https://api.ipify.org`, `https://ifconfig.me/ip` | HTTPS control endpoint, repeatable |
| `--timeout` | `20` | probe timeout in seconds |
| `--status-interval` | `15` | status poll interval in seconds |
| `--probe-interval` | `60` | probe interval in seconds |
| `--snapshot-interval` | `600` | subscription snapshot interval in seconds |
| `--heartbeat-interval` | `300` | heartbeat event interval in seconds |
| `--retries` | `3` | consecutive failures before a router outage is recorded |
| `--marker` | `vpmon-` | name prefix that identifies a test-created subscription |
| `--curl` | `curl` | curl binary |
| `--config` | — | JSON file with defaults for the options above |

`run` performs `preflight` first and refuses to start when it fails. There is no
option that skips the tunnel probe.

## 5. Manual overnight sequence

1. Install and verify the Test Build (`tools/test-install.sh`).
2. Confirm the VPN Manager entry in LuCI **Services**.
3. Add one real server in LuCI.
4. Start the runner in WSL2 (`run`).
5. Select that server in LuCI.
6. The runner records the selection and waits for saved/applied confirmation.
7. Change the strategy to `random`; the runner records the transition.
8. Change the strategy to `leastPing`; the runner records the transition and the
   Observatory freshness.
9. Configure a subscription update interval (for example three hours).
10. Leave the runner active overnight.
11. In the morning press Ctrl+C once.
12. The runner finishes the current operation, collects the final state and logs,
    sanitizes, scans and writes the package.

The runner never changes the strategy, selects a server, adds a subscription or
modifies router configuration. A missing server switch under `random` is not a
failure and is not reported as one.

## 6. What is recorded

| File | Content |
|---|---|
| `events.jsonl` | append-only timeline: state transitions, probe changes, subscription events, errors |
| `probes.csv` | one row per probe: endpoint, result, category, status, latency, bytes, exit pseudonym |
| `snapshots/*.json` | sanitized subscription and selection snapshots |
| `router-logs/` | bounded tails of the two Xray logs and `logread` lines for `vpnmanager` |
| `report.md` | final summary, facts and limitations |
| `manifest.json` | file list, sizes, SHA-256, time range, sanitization status |
| `scan.json` | final secret-leak scan result |
| `PACKAGE-READY.json` | archive name and SHA-256, written only when the scan passes |
| `evidence.tar.gz` | the package, created only after a passing scan |

## 7. Probe semantics

- The probe is `curl --socks5-hostname`, so the destination name is resolved at
  the proxy (SOCKS5h). Local WSL DNS cannot create a false positive.
- Only an HTTP 2xx response through the proxy counts as success.
- Failure categories: `dns_failure`, `connect_failure`, `tls_failure`,
  `timeout`, `proxy_failure`, `http_error`, `empty_reply`, `recv_failure`,
  `curl_error`.
- Two independent endpoints are used. One failing endpoint is recorded, not
  hidden.
- The exit address is compared with the router WAN address. A match records
  `vpn_bypass_suspected`.

## 8. Subscription snapshots and comparison

A snapshot keeps the stable server ID, protocol, transport, security, port,
profile assignment, enabled state, order and non-secret metadata. Host names are
kept; IP literals are pseudonymized.

Comparison uses the stable server ID, so provider reordering is not reported as
removal plus addition. Outcomes:

- `unchanged`
- `reordered`
- `metadata_only`
- `server_set_changed` (added, removed or a changed connection field)

An update outcome additionally distinguishes `download_failed`,
`persistence_failed`, `validation_rejected`, `rejected_all`,
`partial_rejection` and `update_failed`. An HTTP 200 response is never treated
as a successful update.

## 9. Sanitization policy

Removed or replaced before a value reaches a file:

- UUIDs, passwords, tokens, cookies, authorization headers, session identifiers;
- subscription URLs and query parameters;
- REALITY private keys, PEM private keys, other private material;
- raw Xray configuration with secrets.

IP policy:

- private, loopback, link-local and reserved addresses are never written;
- a public exit address is replaced by a stable pseudonym (`public-ip-<hash>`);
- a server host that is a domain name is kept, because it is needed for
  diagnosis and is not a credential;
- a server host that is an IP literal becomes `server-ip-<hash>`.

Every record passes through structured redaction before it is written. A final
scan of every file checks known secret patterns and known literal values. If the
scan fails, no archive is created, `SANITIZATION-FAILED.json` is written, and the
failure names the file, line and rule only — never the value.

## 10. Cleanup

Cleanup is separate and never runs on Ctrl+C.

1. `baseline.json` from `preflight` lists the subscription, server and profile
   IDs that existed before the test.
2. A current subscription is removed only when it is absent from the baseline
   **and** its name starts with `--marker`.
3. Any other new object is ambiguous: the plan refuses everything and asks the
   owner.
4. The command is idempotent: a second run finds nothing to remove.
5. It never deletes `/etc/vpnmanager`, never removes the package and never uses
   `--all`.

## 11. Known limitations

- The test inbound does not exist yet; the overnight run is blocked on the owner
  decision in section 3.
- The runner observes the API. It cannot prove that a LuCI click caused a change;
  it records the resulting state.
- `vpnmanager.logs.tail` returns `VM_ERR_UNSUPPORTED` in this build, so logs are
  collected with bounded SSH `tail` commands.
- One server and one provider are not a compatibility statement.
- No system-wide interception exists in Phase 4; the probes use the test inbound,
  not the device traffic path.

## 12. Host tests

```sh
sh tools/overnight/test.sh
```

The suite covers probe classification, SOCKS5h command construction, loopback
enforcement, malformed API replies, router outages, Ctrl+C finalization,
subscription outcomes, sanitization and the leak scan, IP pseudonyms, cleanup
safety and the read-only method allowlist.
