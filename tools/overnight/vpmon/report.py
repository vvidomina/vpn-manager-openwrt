"""Final Markdown report.

The report separates observed facts from inferred causes. Every number comes
from the recorded events, the probe CSV or the snapshots; nothing is estimated.
"""

from __future__ import annotations

from collections import Counter, defaultdict
from datetime import datetime


def _parse(ts: str) -> datetime | None:
    if not ts:
        return None
    try:
        return datetime.strptime(ts.replace("Z", "+0000"), "%Y-%m-%dT%H:%M:%S.%f%z")
    except ValueError:
        try:
            return datetime.strptime(ts.replace("Z", "+0000"), "%Y-%m-%dT%H:%M:%S%z")
        except ValueError:
            return None


def _duration(start: str, end: str) -> str:
    first, last = _parse(start), _parse(end)
    if not first or not last:
        return "unknown"
    seconds = int((last - first).total_seconds())
    hours, rest = divmod(seconds, 3600)
    minutes, secs = divmod(rest, 60)
    return f"{hours}h {minutes}m {secs}s"


def _events(events: list[dict], name: str) -> list[dict]:
    return [event for event in events if event.get("event") == name]


def _latency(values: list[int]) -> str:
    if not values:
        return "—"
    ordered = sorted(values)
    average = sum(ordered) // len(ordered)
    middle = ordered[len(ordered) // 2]
    return f"{ordered[0]} / {average} / {middle} / {ordered[-1]}"


def build_report(
    summary: dict,
    events: list[dict],
    probes: list[dict],
    scan: dict,
    manifest: dict,
    config: dict,
) -> str:
    lines: list[str] = []
    add = lines.append

    add("# Overnight VPN tunnel integration test — evidence report")
    add("")
    add(f"- Runner version: `{config.get('version')}`")
    add(f"- Started: `{summary.get('started_at')}`")
    add(f"- Finished: `{summary.get('finished_at')}`")
    add(f"- Duration: {_duration(summary.get('started_at', ''), summary.get('finished_at', ''))}")
    add(f"- Stop reason: `{summary.get('stopped_by') or 'not recorded'}`")
    add("")

    identity = summary.get("identity") or {}
    build = summary.get("build") or {}
    add("## 1. Environment")
    add("")
    add("| Item | Value |")
    add("|---|---|")
    add(f"| Router | {identity.get('model') or 'unknown'} |")
    add(f"| OpenWrt | {identity.get('release') or 'unknown'} {identity.get('revision') or ''} |")
    add(f"| Architecture | {identity.get('arch') or 'unknown'} |")
    add(f"| Test Build | {build.get('build_id') or 'not recorded'} |")
    add(f"| vpnmand version | {build.get('vpnmand_version') or 'not recorded'} |")
    add(f"| Xray version | {build.get('xray_version') or 'not recorded'} |")
    add(f"| Observation mode | {summary.get('observation_mode') or 'vpnmand'} |")
    add(f"| Test SOCKS endpoint | `{config.get('socks')}` (loopback only) |")
    add(f"| Control endpoints | {', '.join(config.get('endpoints') or [])} |")
    add(f"| Status interval | {config.get('status_interval')} s |")
    add(f"| Probe interval | {config.get('probe_interval')} s |")
    add("")

    add("## 2. Tunnel probes")
    add("")
    total = int(summary.get("probes_ok", 0)) + int(summary.get("probes_failed", 0))
    add(f"- Attempts: {total}")
    add(f"- Successful HTTPS responses through the tunnel: {summary.get('probes_ok', 0)}")
    add(f"- Failed attempts: {summary.get('probes_failed', 0)}")
    if total:
        add(f"- Availability: {100.0 * int(summary.get('probes_ok', 0)) / total:.1f}%")
    add("")
    per_endpoint: dict[str, list[dict]] = defaultdict(list)
    for row in probes:
        per_endpoint[row.get("endpoint", "")].append(row)
    if per_endpoint:
        add("| Endpoint | Attempts | OK | Failed | Latency min/avg/median/max (ms) |")
        add("|---|---|---|---|---|")
        for endpoint, rows in sorted(per_endpoint.items()):
            ok_rows = [row for row in rows if row.get("ok") == "1"]
            latencies = [int(row["latency_ms"]) for row in ok_rows if row.get("latency_ms")]
            add(
                f"| {endpoint} | {len(rows)} | {len(ok_rows)} | {len(rows) - len(ok_rows)} | "
                f"{_latency(latencies)} |"
            )
        add("")
    categories = Counter(row.get("category", "") for row in probes if row.get("ok") != "1")
    if categories:
        add("| Failure category | Count |")
        add("|---|---|")
        for name, count in sorted(categories.items()):
            add(f"| {name} | {count} |")
        add("")
    add("A successful HTTPS response through the SOCKS endpoint is the only accepted")
    add("evidence of tunnel egress. A running Xray process, an open SOCKS port and an")
    add("Observatory probe are not.")
    add("")

    add("## 3. Harness-managed Xray")
    add("")
    harness = summary.get("harness") or {}
    if summary.get("observation_mode") == "harness":
        add("| Item | Value |")
        add("|---|---|")
        add(f"| Harness PID | {harness.get('harness_pid')} |")
        add(f"| Xray PID | {harness.get('xray_pid')} |")
        add(f"| Harness state | `{harness.get('state')}` (running flag checked separately) |")
        add(f"| Config SHA-256 | `{harness.get('config_sha256')}` |")
        add(f"| Lock | `{config.get('harness', {}).get('lock') if config.get('harness') else 'not recorded'}` |")
        add(f"| SOCKS listener | `{harness.get('listener_address')}:{harness.get('listener_port')}` |")
        add(f"| Observed Xray PIDs | {harness.get('xray_pids')} |")
        add(f"| Identity failures | {summary.get('harness_failures', 0)} |")
        lost = _events(events, "harness_lost")
        if lost:
            add("")
            add("| Time | Kind | Detail |")
            add("|---|---|---|")
            for event in lost:
                data = event.get("data") or {}
                add(f"| {event.get('ts')} | {data.get('kind')} | {data.get('detail') or '—'} |")
        add("")
        add("The harness state file, PID file, `/proc` command line, parent, lock")
        add("descriptor, configuration hash and listener owner were checked. The API")
        add("`process.running=false` is expected here: `vpnmand` does not own this")
        add("test child. It is not a tunnel failure.")
    else:
        add("Harness mode was not used. The Xray PID came from the product API.")
    add("")

    add("## 4. VPN Manager and Xray")
    add("")
    add(f"- Status polls: {summary.get('status_polls', 0)}")
    add(f"- Failed polls: {summary.get('status_failures', 0)}")
    add(f"- Router outage periods: {summary.get('router_outages', 0)}")
    add(f"- Xray process interruptions: {summary.get('process_interruptions', 0)}")
    process_events = _events(events, "process_state")
    if process_events:
        add("")
        add("| Time | Running | PID | Previous |")
        add("|---|---|---|---|")
        for event in process_events:
            data = event.get("data") or {}
            add(
                f"| {event.get('ts')} | {data.get('running')} | {data.get('pid')} | "
                f"{data.get('previous_running')} |"
            )
    daemon_events = _events(events, "daemon_state")
    if daemon_events:
        add("")
        add("| Time | State | Reason |")
        add("|---|---|---|")
        for event in daemon_events:
            data = event.get("data") or {}
            add(f"| {event.get('ts')} | {data.get('state')} | {data.get('reason') or '—'} |")
    add("")

    add("## 5. Saved, applied and pending state")
    add("")
    selection_events = _events(events, "selection_changed")
    if selection_events:
        add("| Time | Changed | Strategy | Mode | Application state | Pending reconnect |")
        add("|---|---|---|---|---|---|")
        for event in selection_events:
            data = event.get("data") or {}
            add(
                f"| {event.get('ts')} | {', '.join(data.get('changed') or [])} | "
                f"{data.get('strategy')} | {data.get('mode')} | "
                f"{data.get('application_state')} | {data.get('pending_reconnect')} |"
            )
    else:
        add("No selection change was observed.")
    add("")
    add("A saved change is not an applied change. `pending_reconnect` means Xray still")
    add("runs the configuration it accepted at start.")
    add("")

    add("## 6. Observatory evidence")
    add("")
    obs_events = _events(events, "observability_state")
    if obs_events:
        add("| Time | State | Error code | Engine down |")
        add("|---|---|---|---|")
        for event in obs_events:
            data = event.get("data") or {}
            add(
                f"| {event.get('ts')} | {data.get('state')} | {data.get('error_code') or '—'} | "
                f"{data.get('engine_down')} |"
            )
    else:
        add("No Observatory state transition was observed.")
    server_events = _events(events, "observability_servers")
    fresh = sum(
        1
        for event in server_events
        for item in (event.get("data") or {}).get("servers") or []
        if item.get("fresh")
    )
    stale = sum(
        1
        for event in server_events
        for item in (event.get("data") or {}).get("servers") or []
        if not item.get("fresh")
    )
    add("")
    add(f"- Observation records with fresh data: {fresh}")
    add(f"- Observation records with stale or missing data: {stale}")
    add("")
    add("Observatory data describes Xray's own probes. It does not prove that client")
    add("traffic uses the tunnel.")
    add("")

    add("## 7. Subscriptions")
    add("")
    add(f"- Update attempts observed: {summary.get('updates_observed', 0)}")
    finished = _events(events, "subscription_update_finished")
    if finished:
        add("")
        add("| Time | Subscription | Outcome | Accepted | Rejected |")
        add("|---|---|---|---|---|")
        for event in finished:
            data = event.get("data") or {}
            report = data.get("report") or {}
            add(
                f"| {event.get('ts')} | {data.get('subscription_id')} | {data.get('outcome')} | "
                f"{report.get('accepted')} | {report.get('rejected')} |"
            )
    else:
        add("No subscription update was observed in this window.")
    add("")
    add("An HTTP 200 response is not a successful update. The outcome above uses the")
    add("subscription state, the import report and the server-set comparison.")
    add("")

    add("## 8. Failures and recoveries")
    add("")
    router_errors = _events(events, "router_error")
    if router_errors:
        add("| Time | Where | Kind | Consecutive |")
        add("|---|---|---|---|")
        for event in router_errors:
            data = event.get("data") or {}
            add(
                f"| {event.get('ts')} | {data.get('where')} | {data.get('kind')} | "
                f"{data.get('consecutive')} |"
            )
    else:
        add("No router or API failure was recorded.")
    probe_changes = _events(events, "probe_state")
    if probe_changes:
        add("")
        add("| Time | Endpoint | Category | Previous |")
        add("|---|---|---|---|")
        for event in probe_changes:
            data = event.get("data") or {}
            add(
                f"| {event.get('ts')} | {data.get('endpoint')} | {data.get('category')} | "
                f"{data.get('previous') or '—'} |"
            )
    add("")
    add(f"- Exit-address changes observed: {len(summary.get('exit_labels') or [])}")
    add(f"- Router WAN baseline available: {summary.get('wan_baseline_known')}")
    add(f"- Probes whose exit address matched the router WAN address: "
        f"{summary.get('bypass_suspected', 0)}")
    add("")
    add("Exit addresses are stored as stable pseudonyms only. A match with the router")
    add("WAN address would indicate that traffic left without the tunnel.")
    add("")

    add("## 9. Sanitization and package")
    add("")
    add(f"- Files in the package: {manifest.get('file_count', 0)}")
    add(f"- Secret-leak scan: {'PASS' if scan.get('ok') else 'FAIL'}")
    if not scan.get("ok"):
        add(f"- Findings: {len(scan.get('findings') or [])} (details in `scan.json`)")
    add(f"- Archive: {manifest.get('archive') or 'not created'}")
    add("")
    add("Sanitization policy: no UUID, password, token, subscription URL, private key,")
    add("session identifier or raw configuration is stored. Server host names are kept")
    add("when they are domain names; IP literals and exit addresses are replaced by")
    add("stable pseudonyms. Private and public addresses are never written.")
    add("")

    add("## 10. Limitations")
    add("")
    add("- The test-only SOCKS inbound is instrumentation, not a product feature. It")
    add("  must be provided by the operator's harness; without it no probe can run.")
    add("- In harness mode the runner observes only. It does not start or stop the")
    add("  harness, Xray or vpnmand.")
    add("- The runner observes the API. It cannot prove that the owner's click in LuCI")
    add("  produced the change; it records the resulting state only.")
    add("- One real server and one provider were used. This is not a compatibility")
    add("  statement for other providers or servers.")
    add("- No system-wide interception exists in Phase 4. The probes use the test")
    add("  inbound, not the device traffic path.")
    add("- The report distinguishes observed facts from inferred causes; an inferred")
    add("  cause is labelled as such.")
    add("")
    add("## 11. Facts and inference")
    add("")
    add("Every table above is built from recorded events, probe rows or snapshots.")
    add("Statements about why a failure happened are inference and are limited to the")
    add("recorded failure category and the sanitized error text.")
    add("")
    return "\n".join(lines)
