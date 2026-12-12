"""Sanitized subscription snapshots and comparison semantics.

A snapshot keeps what is needed to compare two server sets without keeping a
credential: stable server identifiers, protocol, transport, security, port,
profile assignment, enabled state, order and non-secret metadata. Host names
are kept; IP literals are pseudonymized by the IP policy.

Comparison uses the stable server ID, so a provider that reorders its feed is
not reported as a removal plus an addition.
"""

from __future__ import annotations

from .redact import IpPolicy

SERVER_FIELDS = (
    "id",
    "subscription_id",
    "protocol",
    "port",
    "transport",
    "security",
    "sni",
    "flow",
    "path",
    "service_name",
    "alpn",
    "name",
    "order",
    "enabled",
    "restricted",
    "has_credentials",
)

# Fields that describe the record rather than the connection. A change here is
# metadata, not a different server.
METADATA_FIELDS = ("name", "order", "enabled", "restricted")


def server_record(item: dict, ip_policy: IpPolicy) -> dict:
    record = {field: item.get(field) for field in SERVER_FIELDS if field in item}
    host = item.get("host")
    if isinstance(host, str) and host:
        record["host"] = ip_policy.host_label(host)
    record["id"] = str(item.get("id", ""))
    return record


def build_snapshot(
    captured_at: str,
    status: dict,
    servers: list[dict],
    subscriptions: list[dict],
    autoupdate: dict,
    strategy: dict,
    profiles: dict,
    ip_policy: IpPolicy,
) -> dict:
    selection = status.get("selection") or {}
    applied = selection.get("applied") or {}
    assignments = profiles.get("assignments") or []
    return {
        "schema": 1,
        "captured_at": captured_at,
        "servers": [server_record(item, ip_policy) for item in servers],
        "subscriptions": [
            {
                "id": item.get("id"),
                "name": item.get("name"),
                "state": item.get("state"),
                "order": item.get("order"),
                "servers": item.get("servers"),
                "updated_at": item.get("updated_at"),
                "last_error": item.get("last_error"),
            }
            for item in subscriptions
        ],
        "autoupdate": {
            "enabled": autoupdate.get("enabled"),
            "interval_hours": autoupdate.get("interval_hours"),
            "last_run": autoupdate.get("last_run"),
            "next_run": autoupdate.get("next_run"),
        },
        "selection": {
            "strategy": selection.get("strategy"),
            "mode": selection.get("mode"),
            "override_server_id": selection.get("override_server_id"),
            "application_state": selection.get("application_state"),
            "pending_reconnect": selection.get("pending_reconnect"),
            "applied_profile_id": applied.get("profile_id"),
            "applied_servers": applied.get("servers"),
        },
        "saved_strategy": strategy.get("strategy"),
        "assignments": [
            {"server_id": a.get("server_id"), "profile_id": a.get("profile_id")}
            for a in assignments
            if isinstance(a, dict)
        ],
        "profiles": [
            {
                "id": p.get("id"),
                "name": p.get("name"),
                "revision": p.get("revision"),
                "state": p.get("state"),
                "restricted": p.get("restricted"),
                "builtin": p.get("builtin"),
            }
            for p in (profiles.get("items") or [])
            if isinstance(p, dict)
        ],
    }


def compare(previous: dict, current: dict) -> dict:
    """Compare two snapshots by stable server identity."""
    before = {s["id"]: s for s in previous.get("servers", []) if s.get("id")}
    after = {s["id"]: s for s in current.get("servers", []) if s.get("id")}
    added = sorted(set(after) - set(before))
    removed = sorted(set(before) - set(after))
    common = sorted(set(before) & set(after))

    metadata_changed: list[str] = []
    connection_changed: list[str] = []
    order_changed: list[str] = []
    for server_id in common:
        old, new = before[server_id], after[server_id]
        if old.get("order") != new.get("order"):
            order_changed.append(server_id)
        for field in set(old) | set(new):
            if field == "order" or old.get(field) == new.get(field):
                continue
            if field in METADATA_FIELDS:
                metadata_changed.append(server_id)
            else:
                connection_changed.append(server_id)

    if added or removed or connection_changed:
        outcome = "server_set_changed"
    elif metadata_changed:
        outcome = "metadata_only"
    elif order_changed:
        outcome = "reordered"
    else:
        outcome = "unchanged"

    return {
        "outcome": outcome,
        "added": added,
        "removed": removed,
        "metadata_changed": sorted(set(metadata_changed)),
        "connection_changed": sorted(set(connection_changed)),
        "order_changed": order_changed,
        "server_count_before": len(before),
        "server_count_after": len(after),
    }


def _rejected_count(report: dict | None) -> int:
    if not report:
        return 0
    value = report.get("rejected")
    if isinstance(value, list):
        return len(value)
    if isinstance(value, int):
        return value
    return 0


def classify_update(
    before_sub: dict | None,
    after_sub: dict | None,
    report: dict | None,
    comparison: dict | None,
) -> str:
    """Name the outcome of one observed subscription update.

    An HTTP 200 or a finished operation is not a success by itself: the state,
    the import report and the server set are all required.
    """
    after = after_sub or {}
    state = str(after.get("state") or "")
    error = str(after.get("last_error") or "").lower()

    if state == "failed":
        if any(word in error for word in ("download", "fetch", "http", "timeout",
                                          "resolve", "connection", "network")):
            return "download_failed"
        if any(word in error for word in ("storage", "persist", "write", "sync", "disk")):
            return "persistence_failed"
        if any(word in error for word in ("valid", "parse", "reject", "schema", "empty")):
            return "validation_rejected"
        return "update_failed"

    rejected = _rejected_count(report)
    accepted = (report or {}).get("accepted")
    if rejected and accepted in (0, None):
        return "rejected_all"
    if rejected:
        return "partial_rejection"
    if comparison:
        return comparison["outcome"]
    return "unknown"
