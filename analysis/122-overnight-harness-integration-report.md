# Task 122 — Overnight runner integration with the ProcessManager harness

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `2d8192e1b8b288177cb11f02bf5ceeed65904da9` (Task 119)
**Scope:** host implementation and host tests only; no router action, no overnight
run, no build deployment.

**Decision: PASS** for the implementation and host-test scope. The overtime
target-router run remains a separate owner decision. Phase 4 is not accepted.

## 1. Original blocker

Task 116-M1 recorded that the production compiler emits `"inbounds": []` and the
product has no client entry point. Task 119 proved that the existing E-05 harness
`vpmtestctl serve` can run the repository `xray.ProcessManager` with one temporary
loopback SOCKS inbound. The overnight runner, however, required the Xray PID from
`vpnmanager.status.process.pid`. The harness child is not reported there, so
preflight refused to start.

Task 122 removes that observation blocker without changing the product compiler,
API, ACL or lifecycle. It does not add a production inbound and does not make the
harness a product feature.

## 2. Selected design

One new read-only observation mode, `--process-mode harness`, in the existing
runner. The default remains `--process-mode vpnmand`; the old path is unchanged.

The runner reads the existing harness contract and verifies it from independent
evidence. It does not trust the state file alone:

| Evidence | Check |
|---|---|
| State file | valid JSON, `running:true`, positive PID, not a terminal state |
| PID file | integer equal to the state PID |
| `/proc/<pid>/cmdline` | `/usr/bin/xray run -config <runtime>/.xray-*.json` |
| Configuration | SHA-256 of the operator's test configuration equals the runtime copy |
| Parent | `PPid` belongs to a live `vpmtestctl serve` process |
| Parent arguments | `--binary`, `--config`, `--runtime-dir`, `--lock`, `--pid`, `--state` equal the supplied paths |
| Lock | `/proc/<pid>/fd/*` and `/proc/<ppid>/fd/*` contain the supplied lock path |
| Listener | exactly one listener on the SOCKS port, address `127.0.0.1`, owner is the child |
| Process set | exactly one `xray` PID (the child) and one `vpmtestctl` PID (the parent) |
| Product owner | `vpnmanager.status.process.running` is false |
| Start time | `/proc/<pid>/stat` field 22 is recorded and rechecked, so PID reuse is detected |

Every later status poll repeats the bounded identity checks. A stopped harness,
dead or reused PID, lost lock, changed configuration, changed listener or a new
product-owned Xray records `harness_lost`, increments `harness_failures`, stops
monitoring and makes the command exit non-zero. The runner never signals or
controls any process.

### Existing contract facts used

`vpmtestctl serve` writes:

```json
{"running":true,"pid":19865,"started_at":"...","state":"DISABLED_BY_USER"}
```

The `state` field is the core state, not a lifecycle label; `once` writes
`RUNNING`. The `running` flag and PID are authoritative. On unexpected child
exit the harness writes `running:false` (omitted zero value), a derived state and
a reason. On normal stop it writes `STOPPED`. The PID file and runtime
configuration are removed by `ProcessManager.wait`; the lock file remains but no
longer has a holder. All of this is used as-is; no second lifecycle protocol was
invented.

## 3. Reused components and changed files

Reused unchanged:

- `xray.ProcessManager` — the only Xray owner and launcher;
- `vpmtestctl serve` — the existing E-05 harness, including its state, PID and
  lock contract;
- the runner's SSH path, read-only rpcd session, probes, snapshots, events,
  redaction, package and cleanup modules;
- `READ_METHODS` — no write method was added.

Changed:

| File | Change |
|---|---|
| `tools/overnight/vpmon/harness.py` | New read-only identity module: state, PID, `/proc`, parent, lock, hash, listener and process-set checks |
| `tools/overnight/vpmon/router.py` | `listeners(port)` returns address, PID and name; old `listener_pid` kept |
| `tools/overnight/vpmon/cli.py` | `--process-mode`, explicit harness path options, harness preflight branch, mandatory harness preflight for `run`, exit status on identity failure |
| `tools/overnight/vpmon/runner.py` | Harness config, initial verification, per-poll recheck, `harness_lost`, final state and summary fields |
| `tools/overnight/vpmon/report.py` | Observation mode and harness evidence section; API, harness and probe states are separated |
| `tools/overnight/tests/test_harness.py` | 21 new host tests |
| `tools/overnight/tests/test_runner.py` | Section-number assertion updated |
| `tools/overnight/README.md` | Manual harness lifecycle, options, safety boundaries and limitations |

Interface:

```text
vpmon preflight|run --process-mode harness \
  --harness-state PATH --harness-pid PATH --harness-lock PATH \
  --harness-config PATH --harness-runtime PATH \
  --xray-binary /usr/bin/xray ...
```

All harness paths are required and are never guessed. The default mode needs no
new option.

## 4. Security and ownership

- `vpmtestctl` and `xray.ProcessManager` remain the only owners. The runner is a
  read-only observer.
- The runner does not start, stop, signal or restart the harness, Xray or
  `vpnmand`; it contains no kill, reboot, service or procd command.
- The runner does not write router files and does not call a product write
  method. Its rpcd session still grants only `READ_METHODS`.
- A running product-owned Xray is refused, because it would create competing
  owners. In harness mode `process.running=false` is expected and is not treated
  as a tunnel failure.
- The SOCKS endpoint must be loopback; the listener must be `127.0.0.1` and owned
  by exactly the verified child. Wildcard and IPv6 listeners are refused.
- Symlinks, stale state, PID reuse, a wrong parent, a missing lock, a second Xray
  and a changed listener all fail closed.
- Error evidence contains paths, PIDs, hashes and stable error kinds; no
  credentials or raw configuration.

## 5. Host tests

```text
python3 -m unittest discover -s tools/overnight/tests -t tools/overnight
Ran 98 tests
OK
```

98 tests: 77 from Task 116 plus 21 new harness tests. No router, provider or
network was used.

New cases cover:

- valid complete harness preflight (state, PID file, command line, parent,
  configuration hash, lock, listener, process set);
- missing state file, malformed JSON, stale `running:true` with dead PID;
- PID reuse or a mismatched command line;
- wrong parent process and wrong parent arguments;
- missing or lost lock;
- wrong listener owner and non-loopback listener;
- second Xray process and product-owned Xray;
- stopped harness and unexpected child exit (`harness_lost`);
- lost lock after initial verification;
- SSH unreachable/timeout and malformed responses;
- normal `vpnmand` mode and default CLI compatibility;
- missing harness options refused;
- `--skip-preflight` still runs mandatory harness identity checks;
- no process-control command and no write method in the observation path.

`python3 -m compileall` for the package and tests returns 0.

## 6. Compatibility

- Default `vpnmand` mode still compares the listener owner with
  `vpnmanager.status.process.pid`.
- Existing probes, snapshots, cleanup, report and package formats are unchanged,
  except that report section numbers shifted by one to insert the harness
  section; the test was updated.
- No product API, ACL, compiler, generated configuration or router file changed.
- No new dependency, daemon, timer, supervisor or background manager was added.

## 7. Limitations and remaining validation

- Host tests use realistic command-dispatch fixtures. No real harness, router or
  overnight run was exercised in Task 122.
- The real target check remains necessary: start `vpmtestctl serve` with the
  intended test configuration, run `preflight` against it, then monitor and stop
  the harness through its normal signal path.
- The `state` field semantics are documented rather than normalized: `serve`
  writes the core state, so the runner uses `running:true` as the lifecycle flag.
- The runner observes; it cannot prove that a LuCI click caused a change.
- The production compiler still has no inbound. Harness mode uses the operator's
  test configuration and does not close the product seam decision 116-M1.
- One server, one provider and one short window remain the validation boundary.

## 8. Git

- Base: `2d8192e1b8b288177cb11f02bf5ceeed65904da9`.
- All changes are in `work`; no merge into `main`.
- `task77-documentation-corrections.patch` is preserved.
- The report, README, Roadmap and analysis index are part of the same commit.
