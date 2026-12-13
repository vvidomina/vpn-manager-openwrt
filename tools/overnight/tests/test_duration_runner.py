import copy
import tempfile
import unittest
from pathlib import Path

from vpmon.events import EventRecorder
from vpmon.probes import SocksEndpoint
from vpmon.runner import Config, Runner

UUID = "11111111-2222-3333-4444-555555555555"


def status_doc(running=True, pid=100, strategy="random", mode="auto", app="applied",
               pending=False, obs="ok", state="ACTIVE", reason=""):
    return {
        "state": state,
        "reason": reason,
        "process": {"running": running, "pid": pid},
        "selection": {"strategy": strategy, "mode": mode,
                      "application_state": app, "pending_reconnect": pending},
        "observability": {"state": obs, "servers": []},
    }


class Clock:
    def __init__(self):
        self.value = 0.0

    def __call__(self):
        self.value += 1.0
        return self.value


class FakeRouter:
    def __init__(self, statuses):
        self.statuses = statuses
        self.status_index = 0

    def status(self):
        index = min(self.status_index, len(self.statuses) - 1)
        self.status_index += 1
        return copy.deepcopy(self.statuses[index])

    def servers(self):
        return []

    def subscriptions(self):
        return []

    def autoupdate(self):
        return {}

    def strategy(self):
        return {"strategy": "random", "mode": "auto"}

    def profiles(self):
        return {"items": [], "assignments": []}

    def shell(self, command, timeout=20.0):
        return ""


class DurationRunnerTests(unittest.TestCase):
    def test_duration_stops_run(self):
        with tempfile.TemporaryDirectory() as tmp:
            config = Config(
                out_dir=Path(tmp),
                socks=SocksEndpoint("127.0.0.1", 1080),
                endpoints=["https://a.example"],
                status_interval=1,
                probe_interval=1,
                snapshot_interval=100,
                heartbeat_interval=100,
                idle_wait=0,
                duration=3,
            )
            router = FakeRouter([status_doc() for _ in range(100)])
            recorder = EventRecorder(Path(tmp) / "events.jsonl")
            runner = Runner(config, router, recorder, clock=Clock())
            summary = runner.run()
            recorder.close()
            self.assertEqual(summary.stopped_by, "duration_elapsed")
            self.assertGreaterEqual(summary.duration_seconds, 3)


if __name__ == "__main__":
    unittest.main()
