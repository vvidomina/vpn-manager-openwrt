"""Read-only SSH and ubus access to the installed VPN Manager.

The runner uses the approved SSH access path and the existing ubus API only.
It creates one rpcd session, grants it the read methods below and nothing else,
and destroys it at the end. It never calls a write method: server selection,
strategy changes and subscription settings belong to the owner in LuCI.
"""

from __future__ import annotations

import json
import shlex
import subprocess
from dataclasses import dataclass

# The complete set of methods the runner may call. A write method is not in
# this list, so the session cannot change router configuration.
READ_METHODS: tuple[tuple[str, str], ...] = (
    ("vpnmanager", "status"),
    ("vpnmanager.operation", "status"),
    ("vpnmanager.servers", "list"),
    ("vpnmanager.servers", "get"),
    ("vpnmanager.servers", "get_strategy"),
    ("vpnmanager.subscriptions", "list"),
    ("vpnmanager.subscriptions", "report"),
    ("vpnmanager.subscriptions", "get_autoupdate"),
    ("vpnmanager.profiles", "list"),
    ("vpnmanager.logs", "tail"),
)


class RouterUnavailable(Exception):
    """The router or the API could not answer.

    kind is one of: unreachable, timeout, malformed, api_error.
    """

    def __init__(self, kind: str, message: str):
        self.kind = kind
        super().__init__(f"{kind}: {message}")


@dataclass
class SshResult:
    returncode: int
    stdout: str
    stderr: str


class Ssh:
    """One SSH invocation per command. No persistent connection, no daemon."""

    def __init__(self, target: str, ssh: str = "ssh", connect_timeout: int = 8,
                 command_timeout: float = 20.0):
        self.target = target
        self.ssh = ssh
        self.connect_timeout = connect_timeout
        self.command_timeout = command_timeout

    def argv(self, remote: str) -> list[str]:
        return [
            self.ssh,
            "-o", "BatchMode=yes",
            "-o", f"ConnectTimeout={self.connect_timeout}",
            "-o", "ServerAliveInterval=15",
            "-o", "ServerAliveCountMax=3",
            self.target,
            remote,
        ]

    def run(self, remote: str, timeout: float | None = None) -> SshResult:
        limit = self.command_timeout if timeout is None else timeout
        try:
            completed = subprocess.run(
                self.argv(remote),
                capture_output=True,
                text=True,
                timeout=limit,
                check=False,
            )
        except subprocess.TimeoutExpired as exc:
            raise RouterUnavailable("timeout", f"ssh command exceeded {limit:g}s") from exc
        except FileNotFoundError as exc:
            raise RouterUnavailable("unreachable", f"ssh client not found: {self.ssh}") from exc
        if completed.returncode == 255:
            raise RouterUnavailable("unreachable", "ssh connection failed")
        return SshResult(completed.returncode, completed.stdout, completed.stderr)


class Ubus:
    """ubus calls over SSH with one read-only rpcd session."""

    def __init__(self, ssh: Ssh, sid: str | None = None):
        self.ssh = ssh
        self.sid = sid

    def raw_call(self, obj: str, method: str, params: dict | None = None,
                 timeout: float | None = None, allow_empty: bool = False) -> dict:
        payload = dict(params or {})
        if self.sid:
            payload.setdefault("ubus_rpc_session", self.sid)
        remote = "ubus call %s %s %s" % (
            shlex.quote(obj),
            shlex.quote(method),
            shlex.quote(json.dumps(payload, separators=(",", ":"))),
        )
        result = self.ssh.run(remote, timeout=timeout)
        if result.returncode != 0:
            message = (result.stderr or result.stdout or "").strip().splitlines()
            raise RouterUnavailable("api_error", message[-1][:200] if message else "ubus call failed")
        text = result.stdout.strip()
        if not text:
            # session.grant and session.destroy reply with no body on success.
            if allow_empty:
                return {}
            raise RouterUnavailable("malformed", "empty ubus reply")
        try:
            document = json.loads(text)
        except json.JSONDecodeError as exc:
            raise RouterUnavailable("malformed", "ubus reply is not JSON") from exc
        if not isinstance(document, dict):
            raise RouterUnavailable("malformed", "ubus reply is not an object")
        if document.get("ok") is False:
            error = document.get("error") or {}
            code = error.get("code") if isinstance(error, dict) else ""
            raise RouterUnavailable("api_error", str(code or "request refused"))
        return document

    def call(self, obj: str, method: str, params: dict | None = None,
             timeout: float | None = None) -> dict:
        document = self.raw_call(obj, method, params, timeout)
        # The daemon replies with the result table directly. A wrapped reply is
        # accepted too, so a transport change cannot silently break the runner.
        if isinstance(document.get("result"), dict) and "ok" in document:
            return document["result"]
        return document


class ReadSession:
    """Temporary rpcd session with the read methods only."""

    def __init__(self, ubus: Ubus):
        self.ubus = ubus

    def open(self) -> str:
        created = self.ubus.raw_call("session", "create", {}, timeout=10)
        sid = created.get("ubus_rpc_session") or created.get("sid")
        if not isinstance(sid, str) or not sid:
            raise RouterUnavailable("api_error", "session create returned no SID")
        objects = [[obj, method] for obj, method in READ_METHODS]
        self.ubus.raw_call(
            "session",
            "grant",
            {"ubus_rpc_session": sid, "scope": "ubus", "objects": objects},
            timeout=10,
            allow_empty=True,
        )
        self.ubus.sid = sid
        return sid

    def close(self) -> None:
        sid = self.ubus.sid
        if not sid:
            return
        try:
            self.ubus.raw_call(
                "session", "destroy", {"ubus_rpc_session": sid}, timeout=10, allow_empty=True
            )
        except RouterUnavailable:
            pass
        finally:
            self.ubus.sid = None


class Router:
    """Typed read access to the installed application."""

    def __init__(self, ssh: Ssh, ubus: Ubus):
        self.ssh = ssh
        self.ubus = ubus

    # -- identity and environment -------------------------------------------
    def identity(self) -> dict:
        """Router identity from the standard board API, with a file fallback."""
        identity = {"release": "", "revision": "", "arch": "", "model": "",
                    "xray_path": "", "vpnmand_path": ""}
        try:
            board = json.loads(self.shell("ubus call system board", timeout=15))
            release = board.get("release") or {}
            model = board.get("model") or ""
            if isinstance(release, dict):
                identity["release"] = str(release.get("version") or "")
                identity["revision"] = str(release.get("revision") or "")
            if isinstance(model, dict):
                identity["model"] = str(model.get("name") or model.get("id") or "")
            elif isinstance(model, str):
                identity["model"] = model
        except (RouterUnavailable, json.JSONDecodeError):
            result = self.ssh.run("cat /etc/openwrt_release", timeout=15)
            for line in result.stdout.splitlines():
                if "=" not in line:
                    continue
                key, value = line.split("=", 1)
                value = value.strip().strip("'\"")
                if key == "DISTRIB_RELEASE":
                    identity["release"] = value
                elif key == "DISTRIB_REVISION":
                    identity["revision"] = value
        identity["arch"] = self.shell("uname -m", timeout=10).strip()
        identity["xray_path"] = self.shell("command -v xray || true", timeout=10).strip()
        identity["vpnmand_path"] = self.shell("command -v vpnmand || true", timeout=10).strip()
        return identity

    def shell(self, command: str, timeout: float = 20.0) -> str:
        result = self.ssh.run(command, timeout=timeout)
        if result.returncode != 0:
            raise RouterUnavailable("api_error", "remote command failed")
        return result.stdout

    # -- API ----------------------------------------------------------------
    def status(self) -> dict:
        return self.ubus.call("vpnmanager", "status")

    def servers(self) -> list[dict]:
        document = self.ubus.call("vpnmanager.servers", "list")
        items = document.get("items")
        if not isinstance(items, list):
            raise RouterUnavailable("malformed", "servers.list has no items array")
        return [item for item in items if isinstance(item, dict)]

    def subscriptions(self) -> list[dict]:
        document = self.ubus.call("vpnmanager.subscriptions", "list")
        items = document.get("items")
        if not isinstance(items, list):
            raise RouterUnavailable("malformed", "subscriptions.list has no items array")
        return [item for item in items if isinstance(item, dict)]

    def autoupdate(self) -> dict:
        return self.ubus.call("vpnmanager.subscriptions", "get_autoupdate")

    def strategy(self) -> dict:
        return self.ubus.call("vpnmanager.servers", "get_strategy")

    def profiles(self) -> dict:
        return self.ubus.call("vpnmanager.profiles", "list")

    def report(self, subscription_id: str) -> dict:
        return self.ubus.call(
            "vpnmanager.subscriptions", "report", {"id": subscription_id}
        )

    def operation(self, op_id: str) -> dict:
        return self.ubus.call("vpnmanager.operation", "status", {"op_id": op_id})

    def logs_tail(self, name: str, lines: int = 100) -> list[str]:
        document = self.ubus.call(
            "vpnmanager.logs", "tail", {"file": name, "lines": lines}
        )
        items = document.get("lines")
        if not isinstance(items, list):
            raise RouterUnavailable("malformed", "logs.tail has no lines array")
        return [str(item) for item in items]

    # -- listener ownership -------------------------------------------------
    def listeners(self, port: int) -> list[tuple[str, int, str]]:
        """All TCP listeners on a port as (address, PID, process name).

        The address is kept so a wildcard or IPv6 listener cannot be mistaken
        for the required loopback SOCKS endpoint.
        """
        output = self.shell("netstat -lntp 2>/dev/null || true", timeout=15)
        found: list[tuple[str, int, str]] = []
        for line in output.splitlines():
            fields = line.split()
            if len(fields) < 7 or fields[0] not in ("tcp", "tcp6"):
                continue
            local, state, owner = fields[3], fields[5], fields[6]
            if state != "LISTEN" or "/" not in owner:
                continue
            address, _, text_port = local.rpartition(":")
            try:
                number = int(text_port)
                pid = int(owner.split("/", 1)[0])
            except ValueError:
                continue
            if number != port:
                continue
            found.append((address, pid, owner.split("/", 1)[1]))
        return found

    def listener_pid(self, port: int) -> tuple[int, str] | None:
        """PID and process name of the first listener on a port."""
        listeners = self.listeners(port)
        return (listeners[0][1], listeners[0][2]) if listeners else None
