import json
import unittest

from vpmon.router import (
    READ_METHODS,
    ReadSession,
    RouterUnavailable,
    Ssh,
    Ubus,
)

WRITE_METHODS = {
    "enable",
    "disable",
    "reload",
    "set",
    "apply",
    "discard",
    "add",
    "update",
    "remove",
    "reorder",
    "set_strategy",
    "set_override",
    "set_autoupdate",
    "assign",
    "save",
    "set_mode",
    "merge",
    "forget",
    "cancel",
}


class FakeSsh:
    def __init__(self, results):
        self.results = list(results)
        self.commands = []

    def run(self, remote, timeout=None):
        self.commands.append(remote)
        if not self.results:
            raise AssertionError(f"unexpected command: {remote}")
        return self.results.pop(0)


class Result:
    def __init__(self, returncode=0, stdout="", stderr=""):
        self.returncode = returncode
        self.stdout = stdout
        self.stderr = stderr


class AllowlistTest(unittest.TestCase):
    def test_no_write_method_is_granted(self):
        for _obj, method in READ_METHODS:
            self.assertNotIn(method, WRITE_METHODS)

    def test_expected_read_methods_present(self):
        pairs = set(READ_METHODS)
        self.assertIn(("vpnmanager", "status"), pairs)
        self.assertIn(("vpnmanager.servers", "list"), pairs)
        self.assertIn(("vpnmanager.subscriptions", "list"), pairs)
        self.assertIn(("vpnmanager.profiles", "list"), pairs)


class SshTest(unittest.TestCase):
    def test_argv_is_non_interactive_and_bounded(self):
        argv = Ssh("ax3000t").argv("true")
        self.assertIn("BatchMode=yes", argv)
        self.assertIn("ConnectTimeout=8", argv)
        self.assertEqual(argv[-1], "true")
        self.assertEqual(argv[-2], "ax3000t")


class UbusTest(unittest.TestCase):
    def test_call_parses_json(self):
        ssh = FakeSsh([Result(stdout='{"state":"ACTIVE"}')])
        ubus = Ubus(ssh, sid="abc")
        self.assertEqual(ubus.call("vpnmanager", "status"), {"state": "ACTIVE"})
        self.assertIn("ubus_rpc_session", ssh.commands[0])

    def test_empty_reply_is_malformed(self):
        ssh = FakeSsh([Result(stdout="")])
        with self.assertRaises(RouterUnavailable) as caught:
            Ubus(ssh).call("vpnmanager", "status")
        self.assertEqual(caught.exception.kind, "malformed")

    def test_empty_reply_allowed_for_grant(self):
        ssh = FakeSsh([Result(stdout="")])
        self.assertEqual(Ubus(ssh).raw_call("session", "grant", allow_empty=True), {})

    def test_api_error(self):
        ssh = FakeSsh([Result(returncode=1, stderr="Command failed: Not found")])
        with self.assertRaises(RouterUnavailable) as caught:
            Ubus(ssh).call("vpnmanager", "status")
        self.assertEqual(caught.exception.kind, "api_error")

    def test_wrapped_reply_is_unwrapped(self):
        ssh = FakeSsh([Result(stdout=json.dumps({"ok": True, "result": {"state": "ACTIVE"}}))])
        self.assertEqual(Ubus(ssh).call("vpnmanager", "status"), {"state": "ACTIVE"})


class SessionTest(unittest.TestCase):
    def test_open_grants_read_methods_only(self):
        ssh = FakeSsh([
            Result(stdout='{"ubus_rpc_session":"0123456789abcdef0123456789abcdef"}'),
            Result(stdout=""),
        ])
        ubus = Ubus(ssh)
        session = ReadSession(ubus)
        sid = session.open()
        self.assertEqual(sid, "0123456789abcdef0123456789abcdef")
        grant = json.loads(ssh.commands[1].split("'", 1)[1].rsplit("'", 1)[0])
        granted = {tuple(pair) for pair in grant["objects"]}
        self.assertEqual(granted, set(READ_METHODS))
        self.assertEqual(ubus.sid, sid)

    def test_close_destroys_session(self):
        ssh = FakeSsh([
            Result(stdout='{"ubus_rpc_session":"0123456789abcdef0123456789abcdef"}'),
            Result(stdout=""),
            Result(stdout=""),
        ])
        ubus = Ubus(ssh)
        session = ReadSession(ubus)
        session.open()
        session.close()
        self.assertIn("destroy", ssh.commands[-1])
        self.assertIsNone(ubus.sid)


if __name__ == "__main__":
    unittest.main()
