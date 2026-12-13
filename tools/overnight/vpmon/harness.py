"""Read-only identity checks for a harness-managed Xray process.

The overnight runner normally observes the Xray child reported by
``vpnmanager.status.process.pid``. The E-05 harness ``vpmtestctl serve`` owns a
different child through the same ``xray.ProcessManager``: the daemon does not
report it. This module verifies that child from independent evidence:

* the harness state file and PID file;
* ``/proc/<pid>`` command line, parent and start time;
* the ProcessManager lock descriptor held by the child;
* the expected test configuration hash and its runtime copy;
* the loopback SOCKS listener owner;
* the complete set of Xray and harness processes.

It is an observer only. It never starts, stops, signals or writes anything.
"""

from __future__ import annotations

import json
import re
import shlex
from dataclasses import dataclass, field

from .router import Router, RouterUnavailable

# ``serve`` writes the core state (for example DISABLED_BY_USER) together with
# the authoritative ``running`` flag; ``once`` writes RUNNING. A terminal state
# means the child is gone even when a stale file still says running.
TERMINAL_STATES = frozenset({"STOPPED", "START_FAILED", "STOP_FAILED"})


class HarnessError(Exception):
    """A harness identity check failed. ``kind`` is stable for evidence."""

    def __init__(self, kind: str, message: str):
        self.kind = kind
        super().__init__(f"{kind}: {message}")


@dataclass(frozen=True)
class HarnessPaths:
    """Explicit paths supplied by the operator. No path is guessed."""

    state: str
    pid_file: str
    lock: str
    config: str
    runtime: str
    xray_binary: str = "/usr/bin/xray"

    def as_dict(self) -> dict:
        return {
            "state": self.state,
            "pid_file": self.pid_file,
            "lock": self.lock,
            "config": self.config,
            "runtime": self.runtime,
            "xray_binary": self.xray_binary,
        }


@dataclass
class HarnessIdentity:
    xray_pid: int
    harness_pid: int
    xray_start_ticks: int
    harness_start_ticks: int
    config_sha256: str
    runtime_config: str
    state: str
    listener_address: str
    listener_port: int
    xray_pids: list[int] = field(default_factory=list)

    def as_dict(self) -> dict:
        return {
            "xray_pid": self.xray_pid,
            "harness_pid": self.harness_pid,
            "xray_start_ticks": self.xray_start_ticks,
            "harness_start_ticks": self.harness_start_ticks,
            "config_sha256": self.config_sha256,
            "runtime_config": self.runtime_config,
            "state": self.state,
            "listener_address": self.listener_address,
            "listener_port": self.listener_port,
            "xray_pids": list(self.xray_pids),
        }


def _read(router: Router, command: str, timeout: float = 15.0) -> str:
    try:
        return router.shell(command, timeout=timeout)
    except RouterUnavailable as exc:
        raise HarnessError("unreachable", exc.kind) from exc


def _read_text_file(router: Router, path: str) -> str:
    return _read(router, f"cat {shlex.quote(path)}")


def _read_int_file(router: Router, path: str) -> int:
    text = _read_text_file(router, path).strip()
    try:
        value = int(text.splitlines()[0])
    except (ValueError, IndexError) as exc:
        raise HarnessError("malformed_pid_file", f"not an integer: {path}") from exc
    if value <= 0:
        raise HarnessError("malformed_pid_file", f"not a positive PID: {path}")
    return value


def read_state(router: Router, paths: HarnessPaths) -> dict:
    text = _read_text_file(router, paths.state)
    try:
        document = json.loads(text)
    except json.JSONDecodeError as exc:
        raise HarnessError("malformed_state", "state file is not JSON") from exc
    if not isinstance(document, dict):
        raise HarnessError("malformed_state", "state file is not an object")
    if document.get("running") is not True:
        reason = str(document.get("reason") or document.get("state") or "not running")
        raise HarnessError("harness_stopped", reason[:200])
    pid = document.get("pid")
    if not isinstance(pid, int) or isinstance(pid, bool) or pid <= 0:
        raise HarnessError("malformed_state", "state has no valid pid")
    state = str(document.get("state") or "")
    if state in TERMINAL_STATES:
        raise HarnessError("harness_stopped", state)
    return document


def _start_ticks(router: Router, pid: int) -> int:
    text = _read(router, f"awk '{{print $22}}' /proc/{pid}/stat").strip()
    try:
        return int(text)
    except ValueError as exc:
        raise HarnessError("pid_missing", f"no start time for pid {pid}") from exc


def _cmdline(router: Router, pid: int) -> list[str]:
    text = _read(router, f"cat /proc/{pid}/cmdline")
    return [part for part in text.split("\x00") if part]


def _flag(argv: list[str], name: str) -> str | None:
    try:
        index = argv.index(name)
    except ValueError:
        return None
    if index + 1 >= len(argv):
        return None
    return argv[index + 1]


def _sha256_file(router: Router, path: str) -> str:
    text = _read(router, f"sha256sum {shlex.quote(path)}").strip()
    match = re.match(r"^([0-9a-f]{64})\s+", text)
    if not match:
        raise HarnessError("malformed_hash", f"cannot read a hash for {path}")
    return match.group(1)


def _proc_exists(router: Router, pid: int) -> bool:
    return _read(router, f"[ -d /proc/{pid} ] && echo yes || echo no").strip() == "yes"


def _lock_held(router: Router, pid: int, lock: str) -> bool:
    text = _read(
        router,
        f"for f in /proc/{pid}/fd/*; do readlink \"$f\"; done",
    )
    return any(line.strip() == lock for line in text.splitlines())


def _pid_list(router: Router, name: str) -> list[int]:
    text = _read(router, f"pidof {shlex.quote(name)} 2>/dev/null || true").strip()
    if not text:
        return []
    try:
        return [int(value) for value in text.split()]
    except ValueError as exc:
        raise HarnessError("malformed_process_list", f"pidof {name} is not numeric") from exc


def _verify_child(router: Router, paths: HarnessPaths, pid: int) -> tuple[list[str], str, str]:
    if not _proc_exists(router, pid):
        raise HarnessError("pid_missing", f"pid {pid} is not alive")
    argv = _cmdline(router, pid)
    if len(argv) != 4 or argv[1] != "run" or argv[2] != "-config":
        raise HarnessError("pid_reused", "command line is not the expected Xray run")
    if argv[0] != paths.xray_binary:
        raise HarnessError("pid_reused", "command line uses another Xray binary")
    runtime_config = argv[3]
    prefix = paths.runtime.rstrip("/") + "/"
    if not runtime_config.startswith(prefix) or not re.match(
        r"\.xray-[0-9A-Za-z]+\.json$", runtime_config[len(prefix):]
    ):
        raise HarnessError("pid_reused", "runtime configuration is outside the expected path")
    expected = _sha256_file(router, paths.config)
    actual = _sha256_file(router, runtime_config)
    if expected != actual:
        raise HarnessError("config_mismatch", "runtime configuration differs from the test copy")
    return argv, runtime_config, actual


def _verify_parent(router: Router, paths: HarnessPaths, pid: int) -> tuple[int, list[str]]:
    text = _read(router, f"awk '/^PPid:/{{print $2}}' /proc/{pid}/status").strip()
    try:
        parent = int(text)
    except ValueError as exc:
        raise HarnessError("parent_missing", "cannot read the parent PID") from exc
    if not _proc_exists(router, parent):
        raise HarnessError("parent_missing", "the parent process is gone")
    argv = _cmdline(router, parent)
    if not any("vpmtestctl" in part for part in argv) or "serve" not in argv:
        raise HarnessError("wrong_parent", "parent is not vpmtestctl serve")
    expected = {
        "--state": paths.state,
        "--pid": paths.pid_file,
        "--lock": paths.lock,
        "--config": paths.config,
        "--runtime-dir": paths.runtime,
        "--binary": paths.xray_binary,
    }
    for flag, value in expected.items():
        if _flag(argv, flag) != value:
            raise HarnessError("wrong_parent", f"parent flag {flag} does not match")
    return parent, argv


def verify(router: Router, paths: HarnessPaths, socks_port: int,
           product_status: dict) -> HarnessIdentity:
    """Prove that the live child is the one the named harness owns.

    Raises HarnessError on every missing or contradictory item. The caller must
    refuse to monitor on any error.
    """
    product = product_status.get("process") or {}
    if product.get("running"):
        raise HarnessError(
            "product_xray_running",
            "vpnmanager reports a running Xray; competing owners are refused",
        )

    state = read_state(router, paths)
    pid = int(state["pid"])
    pid_file = _read_int_file(router, paths.pid_file)
    if pid_file != pid:
        raise HarnessError("pid_mismatch", "state PID and PID file differ")

    _argv, runtime_config, digest = _verify_child(router, paths, pid)
    parent, _parent_argv = _verify_parent(router, paths, pid)

    if not _lock_held(router, pid, paths.lock):
        raise HarnessError("lock_not_held", "the child does not hold the ProcessManager lock")
    if not _lock_held(router, parent, paths.lock):
        raise HarnessError("lock_not_held", "the harness does not hold the ProcessManager lock")

    xray_pids = _pid_list(router, "xray")
    if xray_pids != [pid]:
        raise HarnessError("unexpected_xray_process", f"xray PIDs: {xray_pids}")
    harness_pids = _pid_list(router, "vpmtestctl")
    if harness_pids != [parent]:
        raise HarnessError("unexpected_harness_process", f"vpmtestctl PIDs: {harness_pids}")

    try:
        listeners = router.listeners(socks_port)
    except RouterUnavailable as exc:
        raise HarnessError("unreachable", exc.kind) from exc
    if len(listeners) != 1:
        raise HarnessError("listener_missing", f"{len(listeners)} listeners on port {socks_port}")
    address, owner, name = listeners[0]
    if address != "127.0.0.1":
        raise HarnessError("non_loopback_listener", f"listener address is {address}")
    if owner != pid or name != "xray":
        raise HarnessError("listener_owner_mismatch", f"owner is {owner}/{name}")

    if not _proc_exists(router, pid) or not _proc_exists(router, parent):
        raise HarnessError("pid_missing", "the child or harness disappeared during verification")

    return HarnessIdentity(
        xray_pid=pid,
        harness_pid=parent,
        xray_start_ticks=_start_ticks(router, pid),
        harness_start_ticks=_start_ticks(router, parent),
        config_sha256=digest,
        runtime_config=runtime_config,
        state=str(state.get("state") or ""),
        listener_address=address,
        listener_port=socks_port,
        xray_pids=xray_pids,
    )


def recheck(router: Router, paths: HarnessPaths, socks_port: int,
            identity: HarnessIdentity) -> HarnessIdentity:
    """Re-verify identity after the first check, bounded and read-only."""
    try:
        state = read_state(router, paths)
    except HarnessError:
        raise
    pid = int(state["pid"])
    if pid != identity.xray_pid:
        raise HarnessError("pid_changed", "the harness now reports another PID")
    if _read_int_file(router, paths.pid_file) != pid:
        raise HarnessError("pid_mismatch", "the PID file no longer matches the state")
    if not _proc_exists(router, pid):
        raise HarnessError("pid_missing", "the Xray child is gone")
    if _start_ticks(router, pid) != identity.xray_start_ticks:
        raise HarnessError("pid_reused", "the Xray PID was reused")
    if not _proc_exists(router, identity.harness_pid):
        raise HarnessError("harness_stopped", "the harness process is gone")
    if _start_ticks(router, identity.harness_pid) != identity.harness_start_ticks:
        raise HarnessError("harness_stopped", "the harness PID was reused")

    _argv, runtime_config, digest = _verify_child(router, paths, pid)
    if runtime_config != identity.runtime_config or digest != identity.config_sha256:
        raise HarnessError("config_mismatch", "the runtime configuration changed")
    if not _lock_held(router, pid, paths.lock):
        raise HarnessError("lock_not_held", "the child lost the ProcessManager lock")
    if _pid_list(router, "xray") != [pid]:
        raise HarnessError("unexpected_xray_process", "the Xray process set changed")
    if _pid_list(router, "vpmtestctl") != [identity.harness_pid]:
        raise HarnessError("unexpected_harness_process", "the harness process set changed")

    try:
        listeners = router.listeners(socks_port)
    except RouterUnavailable as exc:
        raise HarnessError("unreachable", exc.kind) from exc
    if len(listeners) != 1:
        raise HarnessError("listener_lost", "the SOCKS listener disappeared")
    address, owner, name = listeners[0]
    if address != identity.listener_address or owner != pid or name != "xray":
        raise HarnessError("listener_changed", "the SOCKS listener identity changed")
    return identity


def final_state(router: Router, paths: HarnessPaths) -> dict:
    """Read the final harness state without requiring it to be running."""
    try:
        text = _read_text_file(router, paths.state)
        document = json.loads(text)
    except (HarnessError, json.JSONDecodeError):
        return {"available": False}
    if not isinstance(document, dict):
        return {"available": False}
    return {
        "available": True,
        "running": document.get("running"),
        "pid": document.get("pid"),
        "state": document.get("state"),
        "reason": document.get("reason"),
    }
