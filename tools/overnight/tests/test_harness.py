import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from vpmon import harness
from vpmon.cli import (
    OptionError,
    _command_run,
    _config_from_args,
    _preflight,
    build_parser,
    main,
)
from vpmon.events import EventRecorder, read_events
from vpmon.harness import HarnessError, HarnessPaths
from vpmon.probes import ProbeOutcome, SocksEndpoint
from vpmon.router import RouterUnavailable
from vpmon.runner import Config, Runner

PATHS = HarnessPaths(
    state="/tmp/vpm119/state.json",
    pid_file="/tmp/vpm119/xray.pid",
    lock="/tmp/vpm119/xray.lock",
    config="/tmp/vpm119/test-config.json",
    runtime="/tmp/vpm119/runtime",
    xray_binary="/usr/bin/xray",
)
PORT = 10808
XRAY_PID = 4242
HARNESS_PID = 999
CONFIG_SHA = "a" * 64

XRAY_CMDLINE = (
    "/usr/bin/xray\x00run\x00-config\x00/tmp/vpm119/runtime/.xray-123.json\x00"
)
HARNESS_CMDLINE = (
    "/usr/libexec/vpnmanager/vpmtestctl\x00serve\x00"
    "--binary\x00/usr/bin/xray\x00"
    "--config\x00/tmp/vpm119/test-config.json\x00"
    "--runtime-dir\x00/tmp/vpm119/runtime\x00"
    "--lock\x00/tmp/vpm119/xray.lock\x00"
    "--pid\x00/tmp/vpm119/xray.pid\x00"
    "--state\x00/tmp/vpm119/state.json\x00"
)


def status_doc(running=False, pid=0):
    return {
        "state": "DISABLED_BY_USER",
        "reason": "intent=disabled",
        "process": {"running": running, "pid": pid},
        "selection": {"strategy": "random", "mode": "auto",
                      "application_state": "not_applied", "pending_reconnect": False},
        "observability": {"state": "ok", "servers": []},
    }


class FakeHarnessRouter:
    """Read-only command dispatch for the complete harness preflight."""

    def __init__(self):
        self.commands = []
        self.state = {"running": True, "pid": XRAY_PID,
                      "started_at": "2026-12-13T06:23:30Z",
                      "state": "DISABLED_BY_USER"}
        self.pid_file = str(XRAY_PID)
        self.alive = {XRAY_PID, HARNESS_PID}
        self.parent = HARNESS_PID
        self.cmdlines = {XRAY_PID: XRAY_CMDLINE, HARNESS_PID: HARNESS_CMDLINE}
        self.starts = {XRAY_PID: 1000, HARNESS_PID: 900}
        self.fds = {XRAY_PID: [PATHS.lock], HARNESS_PID: [PATHS.lock]}
        self.pids = {"xray": str(XRAY_PID), "vpmtestctl": str(HARNESS_PID)}
        self.listener_data = [("127.0.0.1", XRAY_PID, "xray")]
        self.config_sha = CONFIG_SHA
        self.runtime_sha = CONFIG_SHA
        self.status_doc = status_doc()

    def identity(self):
        return {"release": "25.12.6", "revision": "r33311", "arch": "aarch64",
                "model": "Xiaomi AX3000T", "xray_path": "/usr/bin/xray",
                "vpnmand_path": "/usr/sbin/vpnmand"}

    def listeners(self, port):
        return list(self.listener_data) if port == PORT else []

    def listener_pid(self, port):
        listeners = self.listeners(port)
        return (listeners[0][1], listeners[0][2]) if listeners else None

    def status(self):
        return json.loads(json.dumps(self.status_doc))

    def servers(self):
        return [{"id": "srv_1"}]

    def subscriptions(self):
        return [{"id": "sub_1", "name": "main", "state": "ok", "updated_at": "t1"}]

    def autoupdate(self):
        return {"enabled": True, "interval_hours": 6}

    def strategy(self):
        return {"strategy": "random", "mode": "auto"}

    def profiles(self):
        return {"items": [], "assignments": []}

    def listeners_for(self, port):
        return list(self.listeners) if port == PORT else []

    def shell(self, command, timeout=20.0):
        self.commands.append(command)
        if command.startswith("cat ") and "/proc/" not in command:
            return self._cat(command.split(" ", 1)[1].strip("'\""))
        if command.startswith("cat /proc/") and command.endswith("/cmdline"):
            pid = int(command.split("/proc/")[1].split("/")[0])
            return self.cmdlines[pid]
        if command.startswith("awk"):
            pid = int(command.split("/proc/")[1].split("/")[0])
            if "status" in command:
                return "%d\n" % self.parent
            return "%d\n" % self.starts[pid]
        if command.startswith("sha256sum "):
            paths = command.split()[1:]
            lines = []
            for path in paths:
                digest = self.config_sha if path == PATHS.config else self.runtime_sha
                lines.append("%s  %s" % (digest, path))
            return "\n".join(lines) + "\n"
        if command.startswith("[ -d /proc/"):
            pid = int(command.split("/proc/")[1].split(" ")[0])
            return "yes\n" if pid in self.alive else "no\n"
        if "readlink" in command:
            pid = int(command.split("/proc/")[1].split("/")[0])
            return "\n".join(self.fds.get(pid, [])) + "\n"
        if command.startswith("pidof "):
            name = command.split()[1]
            return self.pids.get(name, "") + "\n"
        if command.startswith("netstat "):
            return "".join(
                "tcp 0 0 %s:%d 0.0.0.0:* LISTEN %d/%s\n" % (address, PORT, pid, name)
                for address, pid, name in self.listener_data
            )
        if command == "ubus call system board":
            return json.dumps({"release": {"version": "25.12.6",
                                           "revision": "r33311"},
                               "model": {"name": "Xiaomi AX3000T"}})
        if command == "uname -m":
            return "aarch64\n"
        if command == "command -v xray || true":
            return "/usr/bin/xray\n"
        if command == "command -v vpnmand || true":
            return "/usr/sbin/vpnmand\n"
        if command.startswith("/usr/sbin/vpnmand -version"):
            return "vpnmand 0.2.0-lifecycle\n"
        if command.startswith("/usr/bin/xray version"):
            return "Xray 26.11.9\n"
        if command.startswith("cat /etc/vpnmanager-test/manifest.json"):
            return json.dumps({"build_id": "20261213T055101Z-4f97c67"})
        raise RouterUnavailable("api_error", "unexpected command: " + command)

    def _cat(self, path):
        if path == PATHS.state:
            return json.dumps(self.state)
        if path == PATHS.pid_file:
            return self.pid_file + "\n"
        raise RouterUnavailable("api_error", "missing file")


def preflight(router):
    config = Config(
        out_dir=Path(tempfile.mkdtemp()),
        socks=SocksEndpoint("127.0.0.1", PORT),
        endpoints=[],
        process_mode="harness",
        harness=PATHS,
    )
    with patch("vpmon.cli.check_endpoint_reachable", return_value=True):
        return _preflight(router, config, probe=False)


class HarnessPreflightTest(unittest.TestCase):
    def test_valid_harness_passes_complete_preflight(self):
        router = FakeHarnessRouter()
        result = preflight(router)
        self.assertTrue(result["ok"], result)
        checks = result["checks"]
        self.assertEqual(checks["process_mode"], "harness")
        self.assertTrue(checks["harness_ok"])
        self.assertFalse(checks["product_xray_running"])
        self.assertEqual(checks["harness"]["xray_pid"], XRAY_PID)
        self.assertEqual(checks["harness"]["harness_pid"], HARNESS_PID)
        self.assertEqual(checks["socks_listener"], ["127.0.0.1", XRAY_PID, "xray"])
        self.assertIsInstance(result["identity"], dict)
        json.dumps(result)

    def test_missing_state_file(self):
        router = FakeHarnessRouter()
        router._cat = lambda _path: (_ for _ in ()).throw(
            RouterUnavailable("api_error", "missing")
        )
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertFalse(result["checks"]["harness_ok"])

    def test_malformed_state(self):
        router = FakeHarnessRouter()
        router.state = "{not json"
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "malformed_state")

    def test_stale_running_state_with_dead_pid(self):
        router = FakeHarnessRouter()
        router.alive.discard(XRAY_PID)
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "pid_missing")

    def test_pid_reuse_is_rejected(self):
        router = FakeHarnessRouter()
        router.cmdlines[XRAY_PID] = "/usr/bin/xray\x00run\x00-config\x00/tmp/other.json\x00"
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "pid_reused")

    def test_wrong_parent_is_rejected(self):
        router = FakeHarnessRouter()
        router.cmdlines[HARNESS_PID] = "/bin/sh\x00-c\x00sleep 1\x00"
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "wrong_parent")

    def test_missing_lock_is_rejected(self):
        router = FakeHarnessRouter()
        router.fds[XRAY_PID] = []
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "lock_not_held")

    def test_wrong_listener_owner_is_rejected(self):
        router = FakeHarnessRouter()
        router.listener_data = [("127.0.0.1", 5555, "xray")]
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "listener_owner_mismatch")

    def test_non_loopback_listener_is_rejected(self):
        router = FakeHarnessRouter()
        router.listener_data = [("0.0.0.0", XRAY_PID, "xray")]
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "non_loopback_listener")

    def test_second_xray_is_rejected(self):
        router = FakeHarnessRouter()
        router.pids["xray"] = "%d 7777" % XRAY_PID
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"],
                         "unexpected_xray_process")

    def test_product_owned_xray_is_rejected(self):
        router = FakeHarnessRouter()
        router.status_doc = status_doc(running=True, pid=555)
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"],
                         "product_xray_running")
        self.assertTrue(result["checks"]["product_xray_running"])

    def test_config_hash_mismatch_is_rejected(self):
        router = FakeHarnessRouter()
        router.runtime_sha = "b" * 64
        result = preflight(router)
        self.assertFalse(result["ok"])
        self.assertEqual(result["checks"]["harness_error"]["kind"], "config_mismatch")

    def test_unreachable_router_is_rejected(self):
        router = FakeHarnessRouter()
        router.shell = lambda *_args, **_kwargs: (_ for _ in ()).throw(
            RouterUnavailable("timeout", "no answer")
        )
        with patch("vpmon.cli.Router", router):
            config = Config(out_dir=Path(tempfile.mkdtemp()),
                            socks=SocksEndpoint("127.0.0.1", PORT),
                            endpoints=[], process_mode="harness", harness=PATHS)
            with patch("vpmon.cli.check_endpoint_reachable", return_value=True):
                result = _preflight(router, config, probe=False)
        self.assertFalse(result["ok"])

    def test_commands_are_read_only_and_never_signal(self):
        router = FakeHarnessRouter()
        preflight(router)
        for command in router.commands:
            for forbidden in ("kill", "reboot", "poweroff", "halt", "restart",
                              "init.d", "procd"):
                self.assertNotIn(forbidden, command.lower())
            self.assertNotIn("ubus call vpnmanager enable", command)
            self.assertNotIn("ubus call vpnmanager disable", command)


class VpnmandCompatibilityTest(unittest.TestCase):
    def test_default_mode_is_vpnmand(self):
        args = build_parser().parse_args(["preflight"])
        self.assertEqual(args.process_mode, "vpnmand")

    def test_harness_mode_requires_all_paths(self):
        args = build_parser().parse_args(["preflight", "--process-mode", "harness"])
        with self.assertRaises(OptionError):
            _config_from_args(args)

    def test_skip_preflight_does_not_bypass_harness_checks(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = build_parser().parse_args([
                "run", "--skip-preflight", "--process-mode", "harness",
                "--harness-state", PATHS.state, "--harness-pid", PATHS.pid_file,
                "--harness-lock", PATHS.lock, "--harness-config", PATHS.config,
                "--harness-runtime", PATHS.runtime, "--out", tmp,
            ])
            router = FakeHarnessRouter()
            with patch("vpmon.cli._preflight",
                       return_value={"ok": False, "checks": {}, "identity": {}, "build": {}}) as called:
                code = _command_run(args, router)
            self.assertEqual(code, 3)
            called.assert_called_once()

    def test_missing_duration_returns_two_after_preflight(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = build_parser().parse_args([
                "run", "--skip-preflight", "--process-mode", "harness",
                "--harness-state", PATHS.state, "--harness-pid", PATHS.pid_file,
                "--harness-lock", PATHS.lock, "--harness-config", PATHS.config,
                "--harness-runtime", PATHS.runtime, "--out", tmp,
                "--yes",
            ])
            router = FakeHarnessRouter()
            with patch("vpmon.cli._preflight",
                       return_value={"ok": True, "checks": {}, "identity": {}, "build": {}}) as called:
                code = _command_run(args, router)
            self.assertEqual(code, 2)
            called.assert_called_once()

    def test_skip_preflight_skips_preflight_in_vpnmand_mode(self):
        with tempfile.TemporaryDirectory() as tmp:
            args = build_parser().parse_args([
                "run", "--skip-preflight", "--process-mode", "vpnmand",
                "--out", tmp, "--yes",
            ])
            router = FakeHarnessRouter()
            with patch("vpmon.cli._preflight") as called:
                code = _command_run(args, router)
            self.assertEqual(code, 2)
            called.assert_not_called()

    def test_vpnmand_preflight_unchanged(self):
        router = FakeHarnessRouter()
        router.status_doc = status_doc(running=True, pid=XRAY_PID)
        config = Config(
            out_dir=Path(tempfile.mkdtemp()),
            socks=SocksEndpoint("127.0.0.1", PORT),
            endpoints=[],
            process_mode="vpnmand",
        )
        with patch("vpmon.cli.check_endpoint_reachable", return_value=True):
            result = _preflight(router, config, probe=False)
        self.assertTrue(result["ok"], result)
        self.assertEqual(result["checks"]["process_mode"], "vpnmand")
        self.assertTrue(result["checks"]["xray_running"])
        self.assertEqual(result["checks"]["xray_pid"], XRAY_PID)


class HarnessRunnerTest(unittest.TestCase):
    def _runner(self, tmp, router):
        config = Config(
            out_dir=Path(tmp),
            socks=SocksEndpoint("127.0.0.1", PORT),
            endpoints=["https://a.example"],
            status_interval=10,
            probe_interval=10,
            snapshot_interval=10,
            heartbeat_interval=10,
            idle_wait=0,
            process_mode="harness",
            harness=PATHS,
        )
        recorder = EventRecorder(Path(tmp) / "events.jsonl")
        runner = Runner(config, router, recorder, probe_fn=lambda *_: None)
        return runner, recorder

    def test_stopped_harness_is_recorded_and_stops(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            runner, recorder = self._runner(tmp, router)
            runner._start_harness()
            self.assertIsNotNone(runner._harness_identity)
            router.state = {"running": False, "state": "STOPPED"}
            alive = runner._recheck_harness(status_doc())
            recorder.close()
            self.assertFalse(alive)
            self.assertEqual(runner.summary.harness_failures, 1)
            self.assertEqual(runner.summary.stopped_by, "harness_lost")
            events = read_events(Path(tmp) / "events.jsonl")
            lost = [e for e in events if e["event"] == "harness_lost"]
            self.assertEqual(lost[0]["data"]["kind"], "harness_stopped")

    def test_unexpected_child_exit_is_recorded(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            runner, recorder = self._runner(tmp, router)
            runner._start_harness()
            router.state = {"running": False, "state": "DEGRADED",
                            "reason": "DEGRADED/ENGINE_DOWN: xray exited"}
            alive = runner._recheck_harness(status_doc())
            recorder.close()
            self.assertFalse(alive)
            events = read_events(Path(tmp) / "events.jsonl")
            lost = [e for e in events if e["event"] == "harness_lost"]
            self.assertEqual(lost[0]["data"]["kind"], "harness_stopped")
            self.assertIn("ENGINE_DOWN", lost[0]["data"]["detail"])

    def test_lost_lock_is_recorded(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            runner, recorder = self._runner(tmp, router)
            runner._start_harness()
            router.fds[XRAY_PID] = []
            alive = runner._recheck_harness(status_doc())
            recorder.close()
            self.assertFalse(alive)
            events = read_events(Path(tmp) / "events.jsonl")
            lost = [e for e in events if e["event"] == "harness_lost"]
            self.assertEqual(lost[0]["data"]["kind"], "lock_not_held")


class PublicCliPathTests(unittest.TestCase):
    def _run_main(self, argv, router):
        with patch("vpmon.cli.Ssh"), patch("vpmon.cli.Ubus"), \
             patch("vpmon.cli.ReadSession") as read_session, \
             patch("vpmon.cli.Router", return_value=router), \
             patch("vpmon.cli.check_endpoint_reachable", return_value=True), \
             patch("vpmon.cli.run_probe",
                   return_value=ProbeOutcome("https://example", True, "ok", 200, 10, 1,
                                            "203.0.113.9")):
            session = read_session.return_value
            session.open = lambda: None
            session.close = lambda: None
            return main(argv)

    def _harness_argv(self, tmp, duration=None, skip=False, identity_ok=True):
        argv = ["run", "--process-mode", "harness",
                "--harness-state", PATHS.state, "--harness-pid", PATHS.pid_file,
                "--harness-lock", PATHS.lock, "--harness-config", PATHS.config,
                "--harness-runtime", PATHS.runtime, "--socks", "127.0.0.1:10808", "--out", tmp, "--yes"]
        if skip:
            argv.insert(1, "--skip-preflight")
        if duration is not None:
            argv[1:1] = ["--duration", duration]
        return argv

    def test_harness_invalid_duration_and_invalid_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            router.alive.discard(XRAY_PID)
            code = self._run_main(self._harness_argv(tmp, duration="-5"), router)
            self.assertEqual(code, 3)

    def test_harness_invalid_duration_and_valid_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            code = self._run_main(self._harness_argv(tmp, duration="-5"), router)
            self.assertEqual(code, 2)

    def test_harness_missing_duration_and_invalid_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            router.alive.discard(XRAY_PID)
            code = self._run_main(self._harness_argv(tmp), router)
            self.assertEqual(code, 3)

    def test_harness_missing_duration_and_valid_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            code = self._run_main(self._harness_argv(tmp), router)
            self.assertEqual(code, 2)

    def test_skip_preflight_does_not_bypass_identity(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            router.alive.discard(XRAY_PID)
            code = self._run_main(self._harness_argv(tmp, skip=True), router)
            self.assertEqual(code, 3)

    def test_vpnmand_mode_retains_behavior(self):
        with tempfile.TemporaryDirectory() as tmp:
            router = FakeHarnessRouter()
            argv = ["run", "--process-mode", "vpnmand", "--out", tmp,
                    "--skip-preflight", "--yes"]
            code = self._run_main(argv, router)
            self.assertEqual(code, 2)

    def test_no_timestamp_refuses_non_empty_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            marker = Path(tmp) / "marker.txt"
            marker.write_text("keep", encoding="utf-8")
            router = FakeHarnessRouter()
            argv = ["run", "--no-timestamp", "--process-mode", "vpnmand",
                    "--out", tmp, "--yes"]
            code = self._run_main(argv, router)
            self.assertEqual(code, 3)
            self.assertEqual(marker.read_text(encoding="utf-8"), "keep")

    def test_storage_failure_returns_before_probes(self):
        router = FakeHarnessRouter()
        argv = ["run", "--process-mode", "vpnmand", "--out", "/proc/cannot/create/here",
                "--skip-preflight", "--yes"]
        code = self._run_main(argv, router)
        self.assertEqual(code, 3)


if __name__ == "__main__":
    unittest.main()
