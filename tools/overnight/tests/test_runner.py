import copy
import json
import tempfile
import unittest
from pathlib import Path

from vpmon.events import EventRecorder, read_events
from vpmon.package import build_manifest, finalize_package, scan_package
from vpmon.probes import ProbeOutcome, SocksEndpoint
from vpmon.report import build_report
from vpmon.router import RouterUnavailable
from vpmon.runner import Config, Runner, read_probes

UUID = "11111111-2222-3333-4444-555555555555"


def status_doc(running=True, pid=100, strategy="random", mode="auto", app="applied",
               pending=False, obs="ok", state="ACTIVE", reason=""):
    return {
        "state": state,
        "reason": reason,
        "process": {"running": running, "pid": pid},
        "selection": {
            "strategy": strategy,
            "mode": mode,
            "application_state": app,
            "pending_reconnect": pending,
        },
        "observability": {
            "state": obs,
            "servers": [
                {"server_id": "srv_1", "alive": True, "fresh": True, "delay_ms": 30}
            ],
        },
    }


def server(server_id, port=443):
    return {
        "id": server_id,
        "subscription_id": "sub_1",
        "protocol": "vless",
        "host": "vpn.example.org",
        "port": port,
        "transport": "tcp",
        "security": "reality",
        "name": "node",
        "order": 1,
        "enabled": True,
        "restricted": False,
        "has_credentials": True,
    }


class Clock:
    def __init__(self):
        self.value = 0.0

    def __call__(self):
        self.value += 100.0
        return self.value


class FakeRouter:
    allowed = {"status", "servers", "subscriptions", "autoupdate", "strategy",
               "profiles", "report", "shell"}

    def __init__(self, statuses, servers=None, subscriptions=None, report=None,
                 stop_after=None, fail_status=0):
        self.statuses = statuses
        self.status_index = 0
        self.servers_data = servers or [server("srv_1")]
        self.subs_data = subscriptions or [
            {"id": "sub_1", "name": "main", "state": "ok", "updated_at": "t1", "servers": 1}
        ]
        self.report_data = report or {"accepted": 1, "rejected": [], "reasons": []}
        self.stop_after = stop_after
        self.fail_status = fail_status
        self.runner = None
        self.calls = []

    def status(self):
        self.calls.append("status")
        if self.fail_status:
            self.fail_status -= 1
            raise RouterUnavailable("timeout", "no answer")
        index = min(self.status_index, len(self.statuses) - 1)
        self.status_index += 1
        if self.stop_after and self.status_index >= self.stop_after and self.runner:
            self.runner.request_stop("test")
        return copy.deepcopy(self.statuses[index])

    def servers(self):
        self.calls.append("servers")
        return copy.deepcopy(self.servers_data)

    def subscriptions(self):
        self.calls.append("subscriptions")
        return copy.deepcopy(self.subs_data)

    def autoupdate(self):
        self.calls.append("autoupdate")
        return {"enabled": True, "interval_hours": 3, "next_run": "2026-12-12T03:00:00Z"}

    def strategy(self):
        self.calls.append("strategy")
        return {"strategy": "random", "mode": "auto"}

    def profiles(self):
        self.calls.append("profiles")
        return {"items": [], "assignments": []}

    def report(self, subscription_id):
        self.calls.append("report")
        return copy.deepcopy(self.report_data)

    def shell(self, command, timeout=20.0):
        self.calls.append("shell")
        return ""


def probe_ok(curl, socks, url, timeout, workdir):
    return ProbeOutcome(url, True, "ok", 200, 120, 12, "203.0.113.9")


def probe_one_down(curl, socks, url, timeout, workdir):
    if url.endswith("b.example"):
        return ProbeOutcome(url, False, "timeout", 0, 20000, 0, None, "timed out")
    return ProbeOutcome(url, True, "ok", 200, 120, 12, "203.0.113.9")


def make_config(tmp):
    return Config(
        out_dir=Path(tmp),
        socks=SocksEndpoint("127.0.0.1", 1080),
        endpoints=["https://a.example", "https://b.example"],
        status_interval=10,
        probe_interval=10,
        snapshot_interval=10,
        heartbeat_interval=10,
        idle_wait=0,
    )


def config_dict(config):
    return {
        "version": config.version,
        "socks": config.socks.label(),
        "endpoints": list(config.endpoints),
        "status_interval": config.status_interval,
        "probe_interval": config.probe_interval,
        "snapshot_interval": config.snapshot_interval,
    }


def run_and_package(tmp, router, probe_fn):
    config = make_config(tmp)
    recorder = EventRecorder(Path(tmp) / "events.jsonl")
    runner = Runner(config, router, recorder, clock=Clock(), probe_fn=probe_fn)
    router.runner = runner
    summary = runner.run()
    recorder.close()
    summary_dict = summary.as_dict()
    events = read_events(Path(tmp) / "events.jsonl")
    probes = read_probes(Path(tmp) / "probes.csv")
    pre_scan = scan_package(Path(tmp))
    manifest = build_manifest(Path(tmp), summary_dict, config_dict(config))
    text = build_report(summary_dict, events, probes, pre_scan, manifest, config_dict(config))
    package = finalize_package(Path(tmp), summary_dict, config_dict(config), text)
    return runner, summary_dict, events, package


class RunnerTest(unittest.TestCase):
    def test_records_transitions_and_builds_package(self):
        statuses = [
            status_doc(),
            status_doc(),
            status_doc(pid=101, strategy="leastPing", app="pending_reconnect",
                       pending=True, obs="stale"),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter(statuses, stop_after=3)
            runner, summary, events, package = run_and_package(tmp, router, probe_ok)
            names = {event["event"] for event in events}
            self.assertIn("process_state", names)
            self.assertIn("selection_changed", names)
            self.assertIn("observability_state", names)
            self.assertIn("probe_state", names)
            self.assertIn("run_finished", names)
            self.assertTrue(package["ok"])
            self.assertTrue((Path(tmp) / "report.md").exists())
            self.assertTrue((Path(tmp) / "manifest.json").exists())
            self.assertTrue((Path(tmp) / "PACKAGE-READY.json").exists())
            self.assertTrue((Path(tmp) / "evidence.tar.gz").exists())
            self.assertGreaterEqual(summary["probes_ok"], 1)
            report = (Path(tmp) / "report.md").read_text(encoding="utf-8")
            self.assertIn("## 2. Tunnel probes", report)
            self.assertIn("## 10. Limitations", report)

    def test_router_outage_is_recorded_and_run_continues(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()], stop_after=1, fail_status=3)
            _, summary, events, package = run_and_package(tmp, router, probe_ok)
            names = [event["event"] for event in events]
            self.assertIn("router_error", names)
            self.assertIn("router_unavailable", names)
            self.assertGreaterEqual(summary["status_failures"], 3)
            self.assertTrue(package["ok"])

    def test_malformed_status_does_not_crash(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([{}], stop_after=1)
            _, _, events, package = run_and_package(tmp, router, probe_ok)
            self.assertIn("api_incomplete", {event["event"] for event in events})
            self.assertTrue(package["ok"])

    def test_no_service_control_call(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()], stop_after=2)
            run_and_package(tmp, router, probe_ok)
            self.assertTrue(set(router.calls) <= FakeRouter.allowed, set(router.calls))

    def test_stop_before_loop_still_finalizes(self):
        with tempfile.TemporaryDirectory() as tmp:
            config = make_config(tmp)
            router = FakeRouter([status_doc()])
            recorder = EventRecorder(Path(tmp) / "events.jsonl")
            runner = Runner(config, router, recorder, clock=Clock(), probe_fn=probe_ok)
            runner.request_stop("sigint")
            summary = runner.run()
            recorder.close()
            self.assertEqual(summary.stopped_by, "sigint")
            self.assertTrue(list((Path(tmp) / "snapshots").glob("*final*.json")))
            self.assertIn("run_finished", {e["event"] for e in read_events(Path(tmp) / "events.jsonl")})
            self.assertTrue(set(router.calls) <= FakeRouter.allowed)

    def test_one_endpoint_down(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()], stop_after=1)
            _, summary, _, package = run_and_package(tmp, router, probe_one_down)
            self.assertEqual(summary["probes_ok"], 1)
            self.assertEqual(summary["probes_failed"], 1)
            self.assertEqual(summary["probe_categories"].get("timeout"), 1)
            report = (Path(tmp) / "report.md").read_text(encoding="utf-8")
            self.assertIn("https://a.example", report)
            self.assertIn("https://b.example", report)
            self.assertTrue(package["ok"])

    def test_both_endpoints_down(self):
        def probe_down(curl, socks, url, timeout, workdir):
            return ProbeOutcome(url, False, "connect_failure", 0, 5000, 0, None, "refused")

        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()], stop_after=1)
            _, summary, _, _ = run_and_package(tmp, router, probe_down)
            self.assertEqual(summary["probes_ok"], 0)
            self.assertEqual(summary["probes_failed"], 2)


class SubscriptionTest(unittest.TestCase):
    def _runner(self, tmp, router):
        config = make_config(tmp)
        recorder = EventRecorder(Path(tmp) / "events.jsonl")
        runner = Runner(config, router, recorder, clock=Clock(), probe_fn=probe_ok)
        router.runner = runner
        return runner, recorder

    def test_unchanged_update(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()])
            runner, recorder = self._runner(tmp, router)
            runner.prepare()
            runner._sub_states = {
                "sub_1": {"id": "sub_1", "name": "main", "state": "ok",
                          "updated_at": "t1", "servers": 1}
            }
            router.subs_data = [{"id": "sub_1", "name": "main", "state": "updating",
                                 "updated_at": "t1", "servers": 1}]
            runner._observe_subscriptions()
            router.subs_data = [{"id": "sub_1", "name": "main", "state": "ok",
                                 "updated_at": "t2", "servers": 1}]
            runner._observe_subscriptions()
            recorder.close()
            events = read_events(Path(tmp) / "events.jsonl")
            finished = [e for e in events if e["event"] == "subscription_update_finished"]
            self.assertEqual(len(finished), 1)
            self.assertEqual(finished[0]["data"]["outcome"], "unchanged")

    def test_changed_server_set(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()])
            runner, recorder = self._runner(tmp, router)
            runner.prepare()
            runner._sub_states = {
                "sub_1": {"id": "sub_1", "name": "main", "state": "ok",
                          "updated_at": "t1", "servers": 1}
            }
            router.subs_data = [{"id": "sub_1", "name": "main", "state": "updating",
                                 "updated_at": "t1", "servers": 1}]
            runner._observe_subscriptions()
            router.servers_data = [server("srv_1"), server("srv_2")]
            router.subs_data = [{"id": "sub_1", "name": "main", "state": "ok",
                                 "updated_at": "t2", "servers": 2}]
            runner._observe_subscriptions()
            recorder.close()
            events = read_events(Path(tmp) / "events.jsonl")
            finished = [e for e in events if e["event"] == "subscription_update_finished"]
            self.assertEqual(finished[0]["data"]["outcome"], "server_set_changed")
            self.assertEqual(finished[0]["data"]["comparison"]["added"], ["srv_2"])


class SanitizationGateTest(unittest.TestCase):
    def test_injected_secret_blocks_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeRouter([status_doc()], stop_after=1)
            _, summary, events, _ = run_and_package(tmp, router, probe_ok)
            leak = Path(tmp) / "leak.txt"
            leak.write_text(f"uuid={UUID}\n", encoding="utf-8")
            config = make_config(tmp)
            text = build_report(summary, events, read_probes(Path(tmp) / "probes.csv"),
                                {"ok": False, "findings": []}, {"file_count": 1},
                                config_dict(config))
            package = finalize_package(Path(tmp), summary, config_dict(config), text)
            self.assertFalse(package["ok"])
            # Previously completed evidence is preserved on a failed scan.
            self.assertTrue((Path(tmp) / "evidence.tar.gz").exists())
            self.assertTrue((Path(tmp) / "PACKAGE-READY.json").exists())
            self.assertTrue((Path(tmp) / "SANITIZATION-FAILED.json").exists())
            failed = json.loads((Path(tmp) / "SANITIZATION-FAILED.json").read_text())
            self.assertFalse(failed["ready"])
            self.assertNotIn(UUID, json.dumps(failed))


if __name__ == "__main__":
    unittest.main()
