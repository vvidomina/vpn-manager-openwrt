"""Sanitization and secret-leak scanning for the evidence package.

Two independent layers protect the evidence:

1. Structured redaction at collection time: sensitive field names are replaced
   before a value reaches a persistent file, and free text is passed through the
   pattern list below.
2. A final scan of every file that is about to enter the archive. The scan
   reports the file, the line and the rule name only; it never prints the
   matched value.

The module is deliberately conservative: a false positive costs one diagnostic
line, a false negative leaks a credential.
"""

from __future__ import annotations

import hashlib
import ipaddress
import re
from dataclasses import dataclass
from typing import Iterable, Sequence

REDACTED = "[redacted]"

# Field names whose value is a secret or a credential-bearing locator. Matching
# is exact after lower-casing and removing '-' and '_', so "privateKey",
# "private_key" and "private-key" are the same key.
SENSITIVE_KEYS = frozenset(
    {
        "uuid",
        "password",
        "passwd",
        "secret",
        "token",
        "accesstoken",
        "refreshtoken",
        "apikey",
        "authorization",
        "cookie",
        "setcookie",
        "privatekey",
        "shortid",
        "sid",
        "ubusrpcsession",
        "url",
        "file",
        "subscriptionurl",
        "credential",
        "credentials",
        "encryption",
        "clientsecret",
        "sessionid",
    }
)

# (rule name, compiled pattern). Order matters only for reporting.
_PATTERNS: tuple[tuple[str, re.Pattern[str]], ...] = (
    ("vless-uri", re.compile(r"vless://[^\s\"'<>]+", re.IGNORECASE)),
    ("vmess-uri", re.compile(r"vmess://[^\s\"'<>]+", re.IGNORECASE)),
    ("trojan-uri", re.compile(r"trojan://[^\s\"'<>]+", re.IGNORECASE)),
    ("hysteria-uri", re.compile(r"hysteria2?://[^\s\"'<>]+", re.IGNORECASE)),
    ("shadowsocks-uri", re.compile(r"ss://[^\s\"'<>]+", re.IGNORECASE)),
    (
        "subscription-url",
        re.compile(r"https?://[^\s\"'<>]*(?:token|sub|uuid|key|auth)=[^\s\"'<>]*", re.IGNORECASE),
    ),
    (
        "uuid",
        re.compile(
            r"\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b"
        ),
    ),
    ("pem-private-key", re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----")),
    (
        "reality-private-key",
        re.compile(r"\bprivate[_-]?key\b\s*[:=]\s*\"?[A-Za-z0-9_+/=-]{16,}", re.IGNORECASE),
    ),
    (
        "bearer-token",
        re.compile(r"\bauthorization\s*:\s*(?:bearer|basic)\s+\S+", re.IGNORECASE),
    ),
    (
        "credential-field",
        re.compile(
            r"\b(?:password|passwd|secret|token|api[_-]?key|uuid|short[_-]?id)\b"
            r"\s*[:=]\s*\"?[^\s\",}]{4,}",
            re.IGNORECASE,
        ),
    ),
    # rpcd session identifiers are 32 lower-case hex characters.
    ("session-id", re.compile(r"\b[0-9a-f]{32}\b")),
)

_RULES: dict[str, re.Pattern[str]] = dict(_PATTERNS)


def _normalize_key(key: str) -> str:
    return key.lower().replace("-", "").replace("_", "")


def is_sensitive_key(key: str) -> bool:
    return _normalize_key(key) in SENSITIVE_KEYS


def sanitize_text(text: str) -> tuple[str, list[str]]:
    """Replace every known secret pattern. Returns the text and rule names."""
    findings: list[str] = []
    clean = text
    for rule, pattern in _PATTERNS:
        clean, count = pattern.subn(f"[redacted:{rule}]", clean)
        if count:
            findings.append(rule)
    return clean, findings


def sanitize_obj(value: object) -> object:
    """Recursively redact a JSON-shaped value."""
    if isinstance(value, dict):
        out: dict[str, object] = {}
        for key, item in value.items():
            if is_sensitive_key(str(key)):
                out[key] = REDACTED if item not in (None, "", False, 0) else item
            else:
                out[key] = sanitize_obj(item)
        return out
    if isinstance(value, (list, tuple)):
        return [sanitize_obj(item) for item in value]
    if isinstance(value, str):
        return sanitize_text(value)[0]
    return value


def pseudonym(kind: str, value: str) -> str:
    """Stable, non-reversible label. The same input always gives the same label."""
    digest = hashlib.sha256(value.encode("utf-8")).hexdigest()[:10]
    return f"{kind}-{digest}"


class IpPolicy:
    """Documented IP handling.

    - Loopback, link-local, private and reserved addresses never appear.
    - A public address is replaced by a stable pseudonym, so a change of the
      exit address is visible without disclosing the address.
    - A server host that is a domain name is kept: it is needed for diagnosis
      and is not a credential. A server host that is an IP literal is
      pseudonymized like any other address.
    """

    def label(self, address: str) -> str:
        try:
            parsed = ipaddress.ip_address(address)
        except ValueError:
            return pseudonym("host", address)
        if (
            parsed.is_private
            or parsed.is_loopback
            or parsed.is_link_local
            or parsed.is_reserved
            or parsed.is_multicast
            or parsed.is_unspecified
        ):
            return pseudonym("private-ip", address)
        return pseudonym("public-ip", address)

    def host_label(self, host: str) -> str:
        try:
            ipaddress.ip_address(host)
        except ValueError:
            return host
        return pseudonym("server-ip", host)


@dataclass(frozen=True)
class Finding:
    path: str
    line: int
    rule: str

    def describe(self) -> str:
        return f"{self.path}:{self.line}: {self.rule}"


class SanitizationError(Exception):
    """Raised when the final scan finds a secret. The message has no secret."""

    def __init__(self, findings: Sequence[Finding]):
        self.findings = list(findings)
        super().__init__(
            "secret-leak scan failed: "
            + ", ".join(f.describe() for f in self.findings[:10])
            + ("" if len(self.findings) <= 10 else f" (+{len(self.findings) - 10} more)")
        )


def scan_paths(paths: Iterable[str], known_secrets: Sequence[str] = ()) -> list[Finding]:
    """Scan files for known secret patterns and for known literal values.

    Files are read as bytes and decoded as latin-1 so that every byte maps to
    one character and no line is skipped. The scan never prints a match.
    """
    literals = [s for s in known_secrets if len(s) >= 8]
    findings: list[Finding] = []
    for path in paths:
        with open(path, "rb") as handle:
            data = handle.read()
        text = data.decode("latin-1")
        for number, line in enumerate(text.split("\n"), 1):
            for rule, pattern in _PATTERNS:
                if pattern.search(line):
                    findings.append(Finding(str(path), number, rule))
            for literal in literals:
                if literal in line:
                    findings.append(Finding(str(path), number, "known-secret"))
    return findings


def assert_clean(paths: Iterable[str], known_secrets: Sequence[str] = ()) -> None:
    findings = scan_paths(paths, known_secrets)
    if findings:
        raise SanitizationError(findings)
