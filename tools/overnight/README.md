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
- Either a product-managed Xray process with a loopback SOCKS inbound, or an
  existing `vpmtestctl serve` harness with a test configuration and a loopback
  SOCKS inbound. See section 3.

## 2. Files

| Path | Purpose |
|---|---|
| `tools/overnight/vpmon.py` | entry point |
| `tools/overnight/vpmon/` | runner package (`harness.py` verifies a harness-managed child) |
| `tools/overnight/tests/` | host tests (no router, no provider, no network) |
| `tools/overnight/test.sh` | runs the host tests |
| `tools/overnight/router-api-check.sh` | read-only API/ACL check, runs on the router |

## 3. Process observation modes

The production compiler emits `"inbounds": []` by design: Phase 4 has no
client entry point, and system-wide interception belongs to Phase 6. A real
probe needs one loopback SOCKS inbound inside an Xray process owned by the
repository's `xray.ProcessManager`.

Two observation modes exist:

- **`vpnmand` (default).** The Xray PID comes from
  `vpnmanager.status.process.pid`. The listener must belong to that PID. This is
  the unchanged product path.
- **`harness`.** The E-05 harness `vpmtestctl serve` owns the Xray child through
  the same `ProcessManager`. The product daemon does not report that child, so
  the runner verifies it from independent evidence: state file, ProcessManager
  PID file (it contains the Xray child PID), `/proc` command line, parent,
  lock descriptor, configuration hash and listener owner.

The operator starts the harness manually before monitoring, for example:

```sh
# On the router: one test-only loopback SOCKS inbound in the test copy.
/usr/libexec/vpnmanager/vpmtestctl serve \
    --binary /usr/bin/xray \
    --config /tmp/vpm119/test-config.json \
    --runtime-dir /tmp/vpm119/runtime \
    --lock /tmp/vpm119/xray.lock \
    --pid /tmp/vpm119/xray.pid \
    --state /tmp/vpm119/state.json
```

The harness state uses `running:true` and the Xray child PID; its `state` field
carries the core state (`DISABLED_BY_USER` in a test run), not a separate RUNNING
label. The runner treats the `running` flag as authoritative and rejects terminal
states. `--pid` names the ProcessManager PID file, not the harness PID. Find the
harness PID as the parent of that child, for example with `pidof vpmtestctl` or
`/proc/<child>/status`.

The runner verifies that:

- the state is running and its PID matches the PID file;
- the child command is `xray run -config <runtime>/.xray-*.json` with the
  expected binary;
- the runtime configuration hash equals the operator's test configuration;
- the parent is `vpmtestctl serve` with the exact supplied paths;
- both the child and the parent hold the ProcessManager lock descriptor;
- the SOCKS listener is `127.0.0.1:<port>` and owned by exactly that child;
- exactly one `xray` and one `vpmtestctl` process exist;
- the product API reports no running Xray (`process.running=false`).

Any missing or contradictory item fails preflight. On a later poll, a stopped
harness, dead or reused PID, lost lock, changed configuration or changed
listener records `harness_lost` and ends monitoring. The runner never starts,
stops or signals the harness, Xray or `vpnmand`.

Create the local forward in WSL2 for the probes:

```sh
ssh -N -L 127.0.0.1:<port>:127.0.0.1:<port> root@192.168.1.1
```

Use the same free loopback port in the SOCKS inbound, the router listener, the
local forward and `--socks`. The product API remains read independently for
subscriptions, servers, profiles, strategy and Observatory state.
`vpnmanager.status.process.running=false` in harness mode is expected: `vpnmand`
intentionally does not own the test child. Stop the harness through its normal
`SIGTERM` handling after monitoring. Send the signal to the `vpmtestctl` process,
not to the PID in the ProcessManager PID file; that PID belongs to Xray.

## 3a. Reproducible harness preparation

This procedure uses only existing repository capabilities. It does not change
product configuration, autostart, or the production compiler. The harness uses a
static Xray configuration: it does not validate live server switching,
balancing, or subscription updates.

### 3a.1 Preconditions

1. Install and verify the Test Build with `tools/test-install.sh`.
2. Confirm that `vpnmand` is running and Xray is stopped.
3. Choose one dedicated temporary directory on the router, for example
   `/tmp/vpm-overnight`. Use the same directory for every path below.
4. Choose a loopback port that is free on the router, for example `10808`.
   The product API remains `127.0.0.1:18085`.

### 3a.2 Obtain the applied configuration

The product path that produces the applied bytes is `vpnmanager.enable`.
`enable` returns an `op_id` immediately. Poll `vpnmanager.operation status`
until the operation reaches `completed` or `failed`. On failure, abort
preparation and do not start the harness.

```sh
# On the router, through an authenticated ubus session:
ENABLE_OP=$(ubus call vpnmanager enable \
    '{"server_id":"<server-id>","profile_id":"<profile-id>"}' | \
    sed -n 's/.*"op_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
while :; do
    STATE=$(ubus call vpnmanager.operation status \
        "{\"op_id\":\"$ENABLE_OP\"}" | \
        sed -n 's/.*"state"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
    case "$STATE" in
        completed) break ;;
        failed) echo "enable failed: $ENABLE_OP"; exit 1 ;;
    esac
    sleep 1
done
```

After successful enable, verify and copy the generated file:

```sh
test -f /etc/vpnmanager/xray/config.json
mkdir -p /tmp/vpm-overnight
cp /etc/vpnmanager/xray/config.json /tmp/vpm-overnight/test-config.json
chmod 600 /tmp/vpm-overnight/test-config.json
test -f /tmp/vpm-overnight/test-config.json
```

Then disable and wait for completion:

```sh
DISABLE_OP=$(ubus call vpnmanager disable | \
    sed -n 's/.*"op_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
while :; do
    STATE=$(ubus call vpnmanager.operation status \
        "{\"op_id\":\"$DISABLE_OP\"}" | \
        sed -n 's/.*"state"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
    case "$STATE" in
        completed) break ;;
        failed) echo "disable failed: $DISABLE_OP"; exit 1 ;;
    esac
    sleep 1
done
```

Verify that Xray is stopped before starting `vpmtestctl serve`:

```sh
ubus call vpnmanager status | grep -q '"running": false'
```

If disable fails or Xray remains running, stop and report the blocker. Do not
start the harness.

### 3a.3 Create the test configuration

Edit only the test copy:

1. Add one `socks` inbound with tag `test-socks`, `listen: 127.0.0.1`, the
   chosen port, and `udp: false`.
2. Change the balancer `fallbackTag` from `direct` to `blackhole`.
3. Do not change outbounds, routing, observatory, or the product API listener.

Validate the test configuration with the installed Xray binary:

```sh
/usr/bin/xray run -test -config /tmp/vpm-overnight/test-config.json
```

The command must print `Configuration OK.` and exit with status 0.

### 3a.4 Create the runtime directory

```sh
mkdir -p /tmp/vpm-overnight/runtime
chmod 700 /tmp/vpm-overnight/runtime
```

### 3a.5 Start the harness

Start `vpmtestctl serve` in a way that keeps it running after the shell exits.
Use the exact paths from the steps above:

```sh
nohup /usr/libexec/vpnmanager/vpmtestctl serve \
    --binary /usr/bin/xray \
    --config /tmp/vpm-overnight/test-config.json \
    --runtime-dir /tmp/vpm-overnight/runtime \
    --lock /tmp/vpm-overnight/xray.lock \
    --pid /tmp/vpm-overnight/xray.pid \
    --state /tmp/vpm-overnight/state.json \
    >/tmp/vpm-overnight/harness.log 2>&1 &
```

The harness owns the Xray child through the repository's `ProcessManager`. It
never launches Xray by another path.

### 3a.6 Establish the SSH local forward

In WSL2, keep this command running in its own terminal:

```sh
ssh -N -L 127.0.0.1:10808:127.0.0.1:10808 <ssh-target>
```

Use the same port in the SOCKS inbound, the router listener, the local forward,
and `--socks`.

### 3a.7 Run the overnight runner

```sh
python3 tools/overnight/vpmon.py run \
    --process-mode harness \
    --harness-state /tmp/vpm-overnight/state.json \
    --harness-pid /tmp/vpm-overnight/xray.pid \
    --harness-lock /tmp/vpm-overnight/xray.lock \
    --harness-config /tmp/vpm-overnight/test-config.json \
    --harness-runtime /tmp/vpm-overnight/runtime \
    --xray-binary /usr/bin/xray \
    --duration 10h \
    --ssh-target <ssh-target> \
    --socks 127.0.0.1:10808 \
    --out "$HOME/VPN-Manager-Test-Results" \
    --yes
```

### 3a.8 Stop the harness safely

Stop only the `vpmtestctl` parent process. Never signal the PID stored in
`xray.pid`; that PID belongs to the Xray child.

```sh
# On the router:
HARNESS_PID=$(awk '/^PPid:/{print $2}' /proc/$(cat /tmp/vpm-overnight/xray.pid)/status)
kill -TERM "$HARNESS_PID"
```

The harness calls `ProcessManager.Stop` and writes `STOPPED` to the state file.

### 3a.9 Post-test verification and cleanup

After the runner finishes and the harness is stopped:

```sh
# On the router:
rm -rf /tmp/vpm-overnight
```

Verify that no test process remains:

```sh
pidof xray
pidof vpmtestctl
find /tmp/vpm-overnight -type f 2>/dev/null
```

The runner output under `$HOME/VPN-Manager-Test-Results` is preserved. It is
not removed by cleanup.

### 3a.10 Recovery after an interrupted test

If the runner is interrupted, the harness may still be running. Do not signal the
Xray child. Stop the harness with the parent PID as shown above, then remove the
dedicated temporary directory. If stale files remain, remove only that directory;
do not remove `/etc/vpnmanager`, the package, or runner output.

## 4. Commands

```sh
# 1. Check the environment and write baseline.json
python3 tools/overnight/vpmon.py preflight \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --out ~/vpm-overnight

# 2. Run until Ctrl+C
python3 tools/overnight/vpmon.py run \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --out ~/vpm-overnight

# Harness mode: the same commands with explicit harness paths
python3 tools/overnight/vpmon.py preflight \
    --process-mode harness \
    --harness-state /tmp/vpm119/state.json \
    --harness-pid /tmp/vpm119/xray.pid \
    --harness-lock /tmp/vpm119/xray.lock \
    --harness-config /tmp/vpm119/test-config.json \
    --harness-runtime /tmp/vpm119/runtime \
    --xray-binary /usr/bin/xray \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --out ~/vpm-harness

# 3. Scan an existing evidence directory again
python3 tools/overnight/vpmon.py verify --out ~/vpm-overnight

# 4. Narrow cleanup of marked test objects (dry run, then --yes)
python3 tools/overnight/vpmon.py cleanup --out ~/vpm-overnight
```

Options (all commands accept the common ones):

| Option | Default | Meaning |
|---|---|---|
| `--process-mode` | `vpnmand` | `vpnmand` (product) or `harness` (`vpmtestctl serve`) |
| `--harness-state` | — | harness state file; required in harness mode |
| `--harness-pid` | — | ProcessManager PID file containing the Xray child PID; required in harness mode |
| `--harness-lock` | — | ProcessManager lock path; required in harness mode |
| `--harness-config` | — | test configuration passed to the harness |
| `--harness-runtime` | — | harness runtime directory |
| `--xray-binary` | `/usr/bin/xray` | expected managed Xray binary |
| `--ssh-target` | `ax3000t` | SSH host or alias |
| `--ssh` | `ssh` | SSH client binary |
| `--out` | `~/VPN-Manager-Test-Results` for `run` and `preflight`; `overnight-evidence` for `verify` | evidence directory |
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
option that skips the tunnel probe. In harness mode, identity validation runs
even with `--skip-preflight`; that flag cannot bypass ownership checks.

## 5. Manual overnight sequence

1. Install and verify the Test Build (`tools/test-install.sh`).
2. Confirm the VPN Manager entry in LuCI **Services**.
3. Add one real server in LuCI.
4. Create the test configuration and start `vpmtestctl serve` with the loopback
   SOCKS inbound and dedicated `/tmp` paths.
5. Open the SSH local forward for the SOCKS port.
6. Start the runner in WSL2 (`run`) with the same explicit paths.
7. Select that server in LuCI.
8. The runner records the selection and waits for saved/applied confirmation.
9. Change the strategy to `random`; the runner records the transition.
10. Change the strategy to `leastPing`; the runner records the transition and the
    Observatory freshness.
11. Configure a subscription update interval (for example three hours).
12. Leave the runner active overnight.
13. In the morning press Ctrl+C once.
14. The runner finishes the current operation, collects the final state and logs,
    sanitizes, scans and writes the package.
15. Stop the harness through its normal signal handling: send `SIGTERM` to the
    `vpmtestctl` parent, not to the Xray PID in the ProcessManager PID file.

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

- The production compiler still has no inbound. Harness mode uses the operator's
  test-only configuration and does not close the product seam decision.
- Harness mode was host-tested only; no target-router overnight run was performed
  in Task 122.
- The runner observes the API. It cannot prove that a LuCI click caused a change;
  it records the resulting state.
- `vpnmanager.logs.tail` returns `VM_ERR_UNSUPPORTED` in this build, so logs are
  collected with bounded SSH `tail` commands.
- One server and one provider are not a compatibility statement.
- No system-wide interception exists in Phase 4; the probes use the test inbound,
  not the device traffic path.

## 12a. Configurable long-running test (Task 124)

The runner now supports an owner-selected bounded duration. The default is
10 hours. No long test starts automatically; the owner must confirm.

Supported durations: `5m`, `30m`, `1h`, `3h`, `6h`, `10h`, `12h`, `24h`,
or a custom value such as `90m`, `2h30m` or `5400` (seconds).

```sh
# Interactive selection
python3 tools/overnight/vpmon.py run --ssh-target ax3000t --socks 127.0.0.1:1080 --yes

# Explicit duration
python3 tools/overnight/vpmon.py run --duration 10h \
    --ssh-target ax3000t --socks 127.0.0.1:1080 --yes

# Custom duration, custom Windows output directory
python3 tools/overnight/vpmon.py run --duration 3h \
    --out 'E:\\VPN-Results' --ssh-target ax3000t --socks 127.0.0.1:1080 --yes
```

Each run creates a separate timestamped directory under the output base
(default `~/VPN-Manager-Test-Results`, resolved from the current WSL2 user's home directory). Previous results are never
overwritten or deleted. Artifacts are written incrementally, so an
interruption preserves collected results. If storage cannot be initialized for
the requested directory, the runner reports the storage failure and stops before
probes or the long-running test begin. It does not select another directory.

Important limitation: the harness uses a static Xray configuration. Changes to
servers, profiles, routing or subscriptions during the test do not
automatically change the running Xray configuration.

### Harness mode (complete WSL2 example)

The harness must already be running on the router before the runner starts.
The runner never starts, stops or signals the harness, Xray or `vpnmand`.

```sh
# On the router, start the test-only harness first (one loopback SOCKS inbound):
/usr/libexec/vpnmanager/vpmtestctl serve \
    --binary /usr/bin/xray \
    --config /tmp/vpm119/test-config.json \
    --runtime-dir /tmp/vpm119/runtime \
    --lock /tmp/vpm119/xray.lock \
    --pid /tmp/vpm119/xray.pid \
    --state /tmp/vpm119/state.json

# In WSL2, with the SSH local forward already open for the SOCKS port:
python3 tools/overnight/vpmon.py run \
    --process-mode harness \
    --harness-state /tmp/vpm119/state.json \
    --harness-pid /tmp/vpm119/xray.pid \
    --harness-lock /tmp/vpm119/xray.lock \
    --harness-config /tmp/vpm119/test-config.json \
    --harness-runtime /tmp/vpm119/runtime \
    --xray-binary /usr/bin/xray \
    --duration 10h \
    --ssh-target ax3000t \
    --socks 127.0.0.1:10808 \
    --out "$HOME/VPN-Manager-Test-Results" \
    --yes
```

All six `--harness-*` paths plus `--process-mode harness` are required in
harness mode. The runner validates harness identity and ownership before any
duration or confirmation error is reported.

## 12. Host tests

```sh
sh tools/overnight/test.sh
```

The suite covers probe classification, SOCKS5h command construction, loopback
enforcement, malformed API replies, router outages, Ctrl+C finalization,
subscription outcomes, sanitization and the leak scan, IP pseudonyms, cleanup
safety, the read-only method allowlist and the harness identity checks (state,
PID file, command line, parent, lock, configuration hash, listener owner,
second process, product-owned Xray, stop and unexpected exit).
