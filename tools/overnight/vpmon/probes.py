"""Real HTTPS probes through a test-only loopback SOCKS endpoint.

The probe uses `curl --socks5-hostname`, which resolves the destination name at
the proxy (SOCKS5h). Local WSL DNS therefore cannot produce a false positive:
the name is resolved on the router side, inside the tunnel path.

A successful probe is the only accepted evidence of tunnel egress. A running
Xray process, an open SOCKS port and an Observatory probe are not.
"""

from __future__ import annotations

import ipaddress
import json
import os
import re
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

LOOPBACK_HOSTS = frozenset({"127.0.0.1", "::1", "localhost"})

# curl exit codes mapped to a failure category (curl(1), EXIT CODES).
CURL_CATEGORIES = {
    5: "proxy_failure",
    6: "dns_failure",
    7: "connect_failure",
    28: "timeout",
    35: "tls_failure",
    51: "tls_failure",
    52: "empty_reply",
    56: "recv_failure",
    58: "tls_failure",
    60: "tls_failure",
    77: "tls_failure",
    83: "tls_failure",
    90: "tls_failure",
    91: "tls_failure",
    97: "proxy_failure",
}


class ProbeError(Exception):
    """A probe could not be attempted at all (configuration or tool problem)."""


@dataclass(frozen=True)
class SocksEndpoint:
    host: str
    port: int

    def __post_init__(self) -> None:
        if self.host not in LOOPBACK_HOSTS:
            raise ProbeError(
                f"SOCKS endpoint must be loopback, got {self.host!r}; "
                "a LAN or WAN listener is not allowed"
            )
        if not (1 <= int(self.port) <= 65535):
            raise ProbeError(f"invalid SOCKS port: {self.port}")

    @classmethod
    def parse(cls, value: str) -> "SocksEndpoint":
        text = value.strip()
        if text.startswith("["):
            host, _, port = text[1:].partition("]:")
        else:
            host, _, port = text.rpartition(":")
        if not host or not port:
            raise ProbeError(f"expected HOST:PORT, got {value!r}")
        try:
            number = int(port)
        except ValueError as exc:
            raise ProbeError(f"invalid SOCKS port: {port!r}") from exc
        return cls(host, number)

    def label(self) -> str:
        return f"{self.host}:{self.port}"


@dataclass
class ProbeOutcome:
    endpoint: str
    ok: bool
    category: str
    http_status: int
    latency_ms: int
    bytes: int
    exit_ip: str | None
    detail: str = ""


def classify(returncode: int, http_status: int) -> str:
    """Map a curl result to one failure category."""
    if returncode == 0:
        if 200 <= http_status < 300:
            return "ok"
        if http_status == 0:
            return "empty_reply"
        return "http_error"
    return CURL_CATEGORIES.get(returncode, "curl_error")


def curl_argv(
    curl: str,
    socks: SocksEndpoint,
    url: str,
    timeout: float,
    body_path: str,
) -> list[str]:
    """Build the probe command. Kept pure so a test can inspect every flag."""
    return [
        curl,
        "--silent",
        "--show-error",
        "--location",
        "--max-time",
        f"{timeout:g}",
        "--connect-timeout",
        f"{min(timeout, 10):g}",
        "--socks5-hostname",
        socks.label(),
        "--ipv4",
        "--output",
        body_path,
        "--write-out",
        "%{http_code}\\n%{time_total}\\n%{size_download}\\n%{remote_ip}\\n",
        url,
    ]


def parse_curl_output(text: str) -> tuple[int, float, int, str]:
    parts = text.strip().splitlines()
    if len(parts) < 3:
        raise ProbeError("curl write-out is incomplete")
    try:
        status = int(parts[0])
        latency = float(parts[1])
        size = int(parts[2])
    except ValueError as exc:
        raise ProbeError("curl write-out is malformed") from exc
    remote = parts[3].strip() if len(parts) > 3 else ""
    return status, latency, size, remote


_IP_RE = re.compile(r"^[0-9a-fA-F:.]+$")


def extract_exit_ip(body: str) -> str | None:
    """Read the exit address from a plain-text or JSON control endpoint."""
    text = body.strip()
    if not text:
        return None
    candidate = text
    if text.startswith("{"):
        try:
            document = json.loads(text)
        except json.JSONDecodeError:
            return None
        for key in ("ip", "origin", "address", "YourFuckingIPAddress"):
            value = document.get(key)
            if isinstance(value, str):
                candidate = value.strip()
                break
        else:
            return None
    candidate = candidate.splitlines()[0].strip()
    if not _IP_RE.match(candidate):
        return None
    try:
        ipaddress.ip_address(candidate)
    except ValueError:
        return None
    return candidate


def run_probe(
    curl: str,
    socks: SocksEndpoint,
    url: str,
    timeout: float,
    workdir: str | os.PathLike[str],
    runner=subprocess.run,
) -> ProbeOutcome:
    """Run one probe. Never raises for a network failure; that is a result."""
    Path(workdir).mkdir(parents=True, exist_ok=True)
    handle, body_path = tempfile.mkstemp(prefix="probe-", suffix=".body", dir=str(workdir))
    os.close(handle)
    try:
        argv = curl_argv(curl, socks, url, timeout, body_path)
        try:
            completed = runner(
                argv,
                capture_output=True,
                text=True,
                timeout=timeout + 10,
                check=False,
            )
        except subprocess.TimeoutExpired:
            return ProbeOutcome(url, False, "timeout", 0, int(timeout * 1000), 0, None,
                                "curl did not finish within the hard limit")
        except FileNotFoundError as exc:
            raise ProbeError(f"curl is not available: {curl}") from exc
        try:
            status, latency, size, _remote = parse_curl_output(completed.stdout)
        except ProbeError:
            status, latency, size = 0, 0.0, 0
        category = classify(completed.returncode, status)
        body = ""
        try:
            with open(body_path, encoding="utf-8", errors="replace") as body_file:
                body = body_file.read(4096)
        except OSError:
            body = ""
        exit_ip = extract_exit_ip(body) if category == "ok" else None
        detail = ""
        if category != "ok":
            lines = (completed.stderr or "").strip().splitlines()
            detail = lines[-1][:200] if lines else ""
        return ProbeOutcome(
            endpoint=url,
            ok=category == "ok",
            category=category,
            http_status=status,
            latency_ms=int(latency * 1000),
            bytes=size,
            exit_ip=exit_ip,
            detail=detail,
        )
    finally:
        try:
            os.unlink(body_path)
        except OSError:
            pass


def check_endpoint_reachable(host: str, port: int, timeout: float = 3.0) -> bool:
    """TCP reachability of the local SOCKS endpoint (not tunnel proof)."""
    import socket

    try:
        with socket.create_connection((host, port), timeout=timeout):
            return True
    except OSError:
        return False
