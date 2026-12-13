"""Test orchestration: polling, probes, snapshots, Ctrl+C finalization.

The runner is a single foreground process. It has no daemon mode, no timer and
no supervisor. Ctrl+C sets a stop flag; the loop finishes the current bounded
operation, collects the final state and writes the evidence package. It never
stops VPN Manager or Xray and never changes router configuration.
"""

from __future__ import annotations

import csv
import json
import os
import time
from collections import Counter
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path

from . import EVIDENCE_SCHEMA, __version__
from .events import EventRecorder, iso, utc_now
from .harness import (
    HarnessError,
    HarnessIdentity,
    HarnessPaths,
    final_state as harness_final_state,
    recheck as recheck_harness,
    verify as verify_harness,
)
from .probes import ProbeOutcome, SocksEndpoint, run_probe
from .redact import IpPolicy, sanitize_obj, sanitize_text
from .router import Router, RouterUnavailable
from .snapshots import build_snapshot, classify_update, compare

PROBE_COLUMNS = (
    "ts",
    "endpoint",
    "ok",
    "category",
    "http_status",
    "latency_ms",
    "bytes",
    "exit_ip",
    "detail",
)


@dataclass
class Config:
    out_dir: Path
    socks: SocksEndpoint
    endpoints: list[str]
    status_interval: float = 15.0
    probe_interval: float = 60.0
    snapshot_interval: float = 600.0
    heartbeat_interval: float = 300.0
    probe_timeout: float = 20.0
    max_retries: int = 3
    retry_backoff: float = 5.0
    curl: str = "curl"
    marker: str = "vpmon-"
    process_mode: str = "vpnmand"
    harness: HarnessPaths | None = None
    idle_wait: float = 0.5
    duration: float = 0.0
    duration_seconds: float = 0.0
    version: str = __version__


@dataclass
class Summary:
    started_at: str = ""
    finished_at: str = ""
    status_polls: int = 0
    status_failures: int = 0
    probes_ok: int = 0
    probes_failed: int = 0
    probe_categories: Counter = field(default_factory=Counter)
    snapshots: int = 0
    updates_observed: int = 0
    router_outages: int = 0
    process_interruptions: int = 0
    exit_labels: list[str] = field(default_factory=list)
    bypass_suspected: int = 0
    wan_baseline_known: bool = False
    endpoints: list[str] = field(default_factory=list)
    build: dict = field(default_factory=dict)
    identity: dict = field(default_factory=dict)
    observation_mode: str = "vpnmand"
    harness: dict = field(default_factory=dict)
    harness_failures: int = 0
    stopped_by: str = ""
    duration_seconds: float = 0.0
    storage_error: str = ""

    def as_dict(self) -> dict:
        data = {
            "started_at": self.started_at,
            "finished_at": self.finished_at,
            "status_polls": self.status_polls,
            "status_failures": self.status_failures,
            "probes_ok": self.probes_ok,
            "probes_failed": self.probes_failed,
            "probe_categories": dict(self.probe_categories),
            "snapshots": self.snapshots,
            "updates_observed": self.updates_observed,
            "router_outages": self.router_outages,
            "process_interruptions": self.process_interruptions,
            "exit_labels": self.exit_labels,
            "bypass_suspected": self.bypass_suspected,
            "wan_baseline_known": self.wan_baseline_known,
            "endpoints": self.endpoints,
            "build": self.build,
            "identity": self.identity,
            "observation_mode": self.observation_mode,
            "harness": self.harness,
            "harness_failures": self.harness_failures,
            "stopped_by": self.stopped_by,
            "duration_seconds": self.duration_seconds,
            "storage_error": self.storage_error,
        }
        return sanitize_obj(data)


class Runner:
    def __init__(
        self,
        config: Config,
        router: Router,
        recorder: EventRecorder,
        clock=time.monotonic,
        wall=utc_now,
        probe_fn=run_probe,
    ):
        self.config = config
        self.router = router
        self.recorder = recorder
        self.clock = clock
        self.wall = wall
        self.probe_fn = probe_fn
        self.ip_policy = IpPolicy()

        self.out_dir = Path(config.out_dir)
        self.probes_path = self.out_dir / "probes.csv"
        self.snapshots_dir = self.out_dir / "snapshots"
        self.logs_dir = self.out_dir / "router-logs"
        self.work_dir = self.out_dir / ".work"

        self.summary = Summary(endpoints=list(config.endpoints))
        self._stop = False
        self._prev_status: dict | None = None
        self._prev_snapshot: dict | None = None
        self._before_update_snapshot: dict | None = None
        self._sub_states: dict[str, dict] = {}
        self._probe_categories: dict[str, str] = {}
        self._exit_label: str | None = None
        self._wan_label: str | None = None
        self._failures = 0
        self._backoff_until = 0.0
        self._next_status = 0.0
        self._next_probe = 0.0
        self._next_snapshot = 0.0
        self._next_heartbeat = 0.0
        self._csv_ready = False
        self._harness_identity: HarnessIdentity | None = None

    # -- lifecycle ----------------------------------------------------------
    def request_stop(self, reason: str = "sigint") -> None:
        self._stop = True
        self.summary.stopped_by = reason

    def prepare(self) -> None:
        for directory in (self.out_dir, self.snapshots_dir, self.logs_dir, self.work_dir):
            directory.mkdir(parents=True, exist_ok=True)
        if not self._csv_ready:
            # Keep an existing probe file: a restarted run must not erase
            # evidence that is already on disk.
            if not self.probes_path.exists() or self.probes_path.stat().st_size == 0:
                with open(self.probes_path, "w", encoding="utf-8", newline="") as handle:
                    csv.writer(handle).writerow(PROBE_COLUMNS)
            self._csv_ready = True

    def run(self) -> Summary:
        self.prepare()
        self._run_started = self.clock()
        self.summary.started_at = iso(self.wall())
        self.summary.duration_seconds = self._duration_value()
        self.recorder.record(
            "run_started",
            version=self.config.version,
            schema=EVIDENCE_SCHEMA,
            duration=self._duration_value(),
            socks=self.config.socks.label(),
            endpoints=list(self.config.endpoints),
            intervals={
                "status": self.config.status_interval,
                "probe": self.config.probe_interval,
                "snapshot": self.config.snapshot_interval,
            },
        )
        self.summary.observation_mode = self.config.process_mode
        self.recorder.record(
            "observation_mode",
            mode=self.config.process_mode,
            socks=self.config.socks.label(),
            harness=self.config.harness.as_dict() if self.config.harness else None,
        )
        if self.config.process_mode == "harness":
            self._start_harness()
        self._wan_label = self._wan_ip_label()
        self.summary.wan_baseline_known = self._wan_label is not None
        while not self._stop:
            now = self.clock()
            if self._duration_value() > 0 and (now - self._run_started) >= self._duration_value():
                self.request_stop("duration_elapsed")
                break
            if now >= self._backoff_until:
                if now >= self._next_status:
                    healthy = self.poll()
                    self._next_status = now + self.config.status_interval
                    if not healthy:
                        # Do not probe or snapshot while the router is away.
                        if self.config.idle_wait:
                            time.sleep(self.config.idle_wait)
                        continue
                if now >= self._next_probe:
                    self.probe_all()
                    self._next_probe = now + self.config.probe_interval
                if now >= self._next_snapshot:
                    self.snapshot("scheduled")
                    self._next_snapshot = now + self.config.snapshot_interval
                if now >= self._next_heartbeat:
                    self.heartbeat()
                    self._next_heartbeat = now + self.config.heartbeat_interval
            if self.config.idle_wait:
                time.sleep(self.config.idle_wait)
        self.recorder.record("run_stopping", reason=self.summary.stopped_by or "requested")
        self.finalize()
        return self.summary

    # -- harness identity ---------------------------------------------------
    def _start_harness(self) -> None:
        try:
            status = self.router.status()
            identity = verify_harness(
                self.router, self.config.harness, self.config.socks.port, status
            )
        except (RouterUnavailable, HarnessError) as exc:
            kind = getattr(exc, "kind", "unreachable")
            self.summary.harness_failures += 1
            self.recorder.record("harness_preflight_failed", kind=kind, detail=str(exc)[:200])
            self.request_stop("harness_preflight_failed")
            return
        self._harness_identity = identity
        self.summary.harness = identity.as_dict()
        self.recorder.record("harness_verified", **identity.as_dict())

    def _recheck_harness(self, status: dict) -> bool:
        if self._harness_identity is None:
            self.recorder.record("harness_lost", kind="not_verified", detail="no identity")
            self.summary.harness_failures += 1
            self.request_stop("harness_lost")
            return False
        process = status.get("process") or {}
        if process.get("running"):
            self.summary.harness_failures += 1
            self.recorder.record(
                "harness_lost",
                kind="product_xray_running",
                product_pid=process.get("pid"),
            )
            self.request_stop("harness_lost")
            return False
        try:
            recheck_harness(
                self.router, self.config.harness, self.config.socks.port,
                self._harness_identity,
            )
        except HarnessError as exc:
            self.summary.harness_failures += 1
            self.recorder.record("harness_lost", kind=exc.kind, detail=str(exc)[:200])
            self.request_stop("harness_lost")
            return False
        return True

    # -- status polling -----------------------------------------------------
    def poll(self) -> bool:
        try:
            status = self.router.status()
        except RouterUnavailable as exc:
            self._on_router_error("status", exc)
            return False
        if self.config.process_mode == "harness" and not self._recheck_harness(status):
            return False
        self._failures = 0
        self.summary.status_polls += 1
        self._observe_status(status)
        self._observe_subscriptions()
        return True

    def _observe_status(self, status: dict) -> None:
        missing = [key for key in ("state", "process", "selection") if key not in status]
        if missing:
            self.recorder.record("api_incomplete", missing=missing)

        process = status.get("process") or {}
        running = process.get("running")
        pid = process.get("pid")
        previous = self._prev_status or {}
        previous_process = previous.get("process") or {}
        if previous and (previous_process.get("running"), previous_process.get("pid")) != (running, pid):
            if previous_process.get("running") and not running:
                self.summary.process_interruptions += 1
            self.recorder.record(
                "process_state",
                running=running,
                pid=pid,
                previous_running=previous_process.get("running"),
            )

        selection = status.get("selection") or {}
        previous_selection = previous.get("selection") or {}
        if previous and selection != previous_selection:
            changed = sorted(
                key
                for key in set(selection) | set(previous_selection)
                if selection.get(key) != previous_selection.get(key)
            )
            self.recorder.record(
                "selection_changed",
                changed=changed,
                strategy=selection.get("strategy"),
                mode=selection.get("mode"),
                override_server_id=selection.get("override_server_id"),
                application_state=selection.get("application_state"),
                pending_reconnect=selection.get("pending_reconnect"),
                applied=selection.get("applied"),
            )

        observability = status.get("observability") or {}
        previous_obs = previous.get("observability") or {}
        if previous and observability.get("state") != previous_obs.get("state"):
            self.recorder.record(
                "observability_state",
                state=observability.get("state"),
                error_code=observability.get("error_code"),
                engine_down=observability.get("engine_down"),
            )
        if previous:
            self._record_observability_servers(observability, previous_obs)

        if previous and (status.get("state"), status.get("reason")) != (
            previous.get("state"),
            previous.get("reason"),
        ):
            self.recorder.record(
                "daemon_state",
                state=status.get("state"),
                reason=status.get("reason"),
                config=status.get("config"),
                config_error=status.get("config_error"),
            )

        self._prev_status = status

    def _record_observability_servers(self, current: dict, previous: dict) -> None:
        def index(block: dict) -> dict:
            return {
                str(item.get("server_id")): item
                for item in (block.get("servers") or [])
                if isinstance(item, dict)
            }

        now, before = index(current), index(previous)
        changed = []
        for server_id in sorted(set(now) | set(before)):
            old, new = before.get(server_id, {}), now.get(server_id, {})
            if (old.get("alive"), old.get("fresh"), old.get("delay_ms")) != (
                new.get("alive"),
                new.get("fresh"),
                new.get("delay_ms"),
            ):
                changed.append(
                    {
                        "server_id": server_id,
                        "alive": new.get("alive"),
                        "fresh": new.get("fresh"),
                        "delay_ms": new.get("delay_ms"),
                    }
                )
        if changed:
            self.recorder.record("observability_servers", servers=changed)

    # -- subscriptions ------------------------------------------------------
    def _observe_subscriptions(self) -> None:
        try:
            subscriptions = self.router.subscriptions()
        except RouterUnavailable as exc:
            self.recorder.record("api_error", where="subscriptions.list", kind=exc.kind)
            return
        for item in subscriptions:
            sub_id = str(item.get("id") or "")
            if not sub_id:
                continue
            previous = self._sub_states.get(sub_id)
            state = item.get("state")
            if previous:
                if previous.get("state") != "updating" and state == "updating":
                    self.recorder.record("subscription_update_started", subscription_id=sub_id)
                    self._before_update_snapshot = self.snapshot("before_update")
                elif previous.get("state") == "updating" and state != "updating":
                    self._finish_update(sub_id, previous, item)
                elif previous.get("updated_at") != item.get("updated_at"):
                    self.recorder.record(
                        "subscription_update_observed",
                        subscription_id=sub_id,
                        previous_updated_at=previous.get("updated_at"),
                        updated_at=item.get("updated_at"),
                    )
                    self._finish_update(sub_id, previous, item, observed=True)
            self._sub_states[sub_id] = item

    def _finish_update(self, sub_id: str, before: dict, after: dict,
                       observed: bool = False) -> None:
        report: dict | None = None
        try:
            report = self.router.report(sub_id)
        except RouterUnavailable as exc:
            self.recorder.record("api_error", where="subscriptions.report", kind=exc.kind)
        snapshot = self.snapshot("after_update" if not observed else "scheduled_update")
        baseline = self._before_update_snapshot or self._prev_snapshot
        comparison = compare(baseline, snapshot) if baseline and snapshot else None
        outcome = classify_update(before, after, report, comparison)
        self.summary.updates_observed += 1
        self.recorder.record(
            "subscription_update_finished",
            subscription_id=sub_id,
            outcome=outcome,
            observed=observed,
            state=after.get("state"),
            last_error=after.get("last_error"),
            report={
                "accepted": (report or {}).get("accepted"),
                "rejected": len((report or {}).get("rejected") or [])
                if isinstance((report or {}).get("rejected"), list)
                else (report or {}).get("rejected"),
                "reasons": ((report or {}).get("reasons") or [])[:10],
            },
            comparison=comparison,
        )
        self._before_update_snapshot = None

    # -- snapshots ----------------------------------------------------------
    def snapshot(self, reason: str) -> dict | None:
        try:
            status = self.router.status()
            servers = self.router.servers()
            subscriptions = self.router.subscriptions()
            autoupdate = self.router.autoupdate()
            strategy = self.router.strategy()
            profiles = self.router.profiles()
        except RouterUnavailable as exc:
            self.recorder.record("snapshot_failed", reason=reason, kind=exc.kind)
            return None
        document = build_snapshot(
            iso(self.wall()),
            status,
            servers,
            subscriptions,
            autoupdate,
            strategy,
            profiles,
            self.ip_policy,
        )
        document = sanitize_obj(document)
        stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
        name = f"{stamp}-{self.summary.snapshots + 1:03d}-{reason}.json"
        path = self.snapshots_dir / name
        path.write_text(json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        self.summary.snapshots += 1
        self._prev_snapshot = document
        self.recorder.record(
            "snapshot",
            reason=reason,
            file=f"snapshots/{name}",
            servers=len(document.get("servers") or []),
            subscriptions=len(document.get("subscriptions") or []),
        )
        return document

    # -- probes -------------------------------------------------------------
    def probe_all(self) -> None:
        for endpoint in self.config.endpoints:
            outcome = self.probe_fn(
                self.config.curl,
                self.config.socks,
                endpoint,
                self.config.probe_timeout,
                self.work_dir,
            )
            self._record_probe(outcome)

    def _record_probe(self, outcome: ProbeOutcome) -> None:
        exit_label = ""
        if outcome.ok and outcome.exit_ip:
            exit_label = self.ip_policy.label(outcome.exit_ip)
            if exit_label != self._exit_label:
                self.recorder.record(
                    "exit_ip_changed",
                    previous=self._exit_label,
                    current=exit_label,
                )
                self._exit_label = exit_label
                if exit_label not in self.summary.exit_labels:
                    self.summary.exit_labels.append(exit_label)
            if self._wan_label and exit_label == self._wan_label:
                self.summary.bypass_suspected += 1
                self.recorder.record("vpn_bypass_suspected", exit_ip=exit_label)
        detail, _ = sanitize_text(outcome.detail or "")
        with open(self.probes_path, "a", encoding="utf-8", newline="") as handle:
            csv.writer(handle).writerow(
                [
                    iso(self.wall()),
                    outcome.endpoint,
                    "1" if outcome.ok else "0",
                    outcome.category,
                    outcome.http_status,
                    outcome.latency_ms,
                    outcome.bytes,
                    exit_label,
                    detail,
                ]
            )
        if outcome.ok:
            self.summary.probes_ok += 1
        else:
            self.summary.probes_failed += 1
        self.summary.probe_categories[outcome.category] += 1
        previous = self._probe_categories.get(outcome.endpoint)
        if previous != outcome.category:
            self.recorder.record(
                "probe_state",
                endpoint=outcome.endpoint,
                category=outcome.category,
                previous=previous,
                http_status=outcome.http_status,
                latency_ms=outcome.latency_ms,
            )
            self._probe_categories[outcome.endpoint] = outcome.category

    # -- heartbeat and errors ----------------------------------------------
    def heartbeat(self) -> None:
        status = self._prev_status or {}
        self.recorder.record(
            "heartbeat",
            status_polls=self.summary.status_polls,
            status_failures=self.summary.status_failures,
            probes_ok=self.summary.probes_ok,
            probes_failed=self.summary.probes_failed,
            snapshots=self.summary.snapshots,
            daemon_state=status.get("state"),
            process=(status.get("process") or {}),
            application_state=(status.get("selection") or {}).get("application_state"),
            observability_state=(status.get("observability") or {}).get("state"),
        )

    def _on_router_error(self, where: str, exc: RouterUnavailable) -> None:
        self._failures += 1
        self.summary.status_failures += 1
        self.recorder.record(
            "router_error",
            where=where,
            kind=exc.kind,
            consecutive=self._failures,
        )
        if self._failures == self.config.max_retries:
            self.summary.router_outages += 1
            self.recorder.record("router_unavailable", consecutive=self._failures)
        delay = min(300.0, self.config.retry_backoff * (2 ** max(0, self._failures - 1)))
        self._backoff_until = self.clock() + delay

    def _wan_ip_label(self) -> str | None:
        command = (
            "for i in wan pppoe-wan; do "
            "ubus call network.interface.$i status 2>/dev/null; done | "
            "sed -n 's/.*\"address\": \"\\([0-9.]*\\)\".*/\\1/p' | head -n 1"
        )
        try:
            output = self.router.shell(command, timeout=15)
        except RouterUnavailable:
            return None
        address = output.strip().splitlines()[0] if output.strip() else ""
        if not address:
            return None
        return self.ip_policy.label(address)

    def _duration_value(self) -> float:
        value = self.config.duration or self.config.duration_seconds
        try:
            return float(value)
        except (TypeError, ValueError):
            return 0.0

    # -- finalization -------------------------------------------------------
    def finalize(self) -> None:
        final_status = None
        try:
            final_status = self.router.status()
        except RouterUnavailable as exc:
            self.recorder.record("final_status_failed", kind=exc.kind)
        final_snapshot = self.snapshot("final")
        if self.config.process_mode == "harness":
            self.recorder.record(
                "harness_final", **harness_final_state(self.router, self.config.harness)
            )
        self._collect_logs()
        self.summary.finished_at = iso(self.wall())
        self.recorder.record(
            "run_finished",
            summary=self.summary.as_dict(),
            final_state=(final_status or {}).get("state"),
            final_process=(final_status or {}).get("process"),
            final_application_state=((final_status or {}).get("selection") or {}).get(
                "application_state"
            ),
            final_observability=(final_status or {}).get("observability"),
            final_snapshot=bool(final_snapshot),
        )

    def _collect_logs(self) -> None:
        sources = (
            ("xray-error.log",
             "tail -n 200 /var/log/vpnmanager/xray/error.log 2>/dev/null || true"),
            ("xray-access.log",
             "tail -n 200 /var/log/vpnmanager/xray/access.log 2>/dev/null || true"),
            ("vpnmand.logread.log",
             "logread 2>/dev/null | grep -i vpnmanager | tail -n 200 || true"),
        )
        for name, command in sources:
            try:
                text = self.router.shell(command, timeout=25)
            except RouterUnavailable as exc:
                self.recorder.record("log_collection_failed", file=name, kind=exc.kind)
                continue
            clean, _ = sanitize_text(text)
            (self.logs_dir / name).write_text(clean, encoding="utf-8")
            self.recorder.record("log_collected", file=f"router-logs/{name}", bytes=len(clean))


def write_json(path: Path, document: object) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        json.dumps(sanitize_obj(document), indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )


def read_probes(path: Path) -> list[dict]:
    if not path.exists():
        return []
    with open(path, encoding="utf-8", newline="") as handle:
        return list(csv.DictReader(handle))


def file_sha256(path: Path) -> str:
    import hashlib

    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(65536), b""):
            digest.update(chunk)
    return digest.hexdigest()


def evidence_files(out_dir: Path) -> list[Path]:
    files = []
    for path in sorted(out_dir.rglob("*")):
        if not path.is_file():
            continue
        if path.name.endswith(".tar.gz") or path.name in ("PACKAGE-READY.json", "scan.json"):
            continue
        if ".work" in path.parts:
            continue
        files.append(path)
    return files


def cleanup_work_dir(out_dir: Path) -> None:
    work = out_dir / ".work"
    if not work.is_dir():
        return
    for path in work.iterdir():
        if path.is_file():
            try:
                os.unlink(path)
            except OSError:
                pass
    try:
        work.rmdir()
    except OSError:
        pass
