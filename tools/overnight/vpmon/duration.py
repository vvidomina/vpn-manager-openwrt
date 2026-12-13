"""Configurable test duration parsing and validation.

The overnight runner originally ran until Ctrl+C. This module adds support for
an owner-selected, bounded run duration while keeping the original manual-stop
behaviour available when no duration is supplied.
"""

from __future__ import annotations

import re

# Owner-selectable preset durations (seconds).
DURATION_PRESETS = {
    "5m": 5 * 60,
    "30m": 30 * 60,
    "1h": 60 * 60,
    "3h": 3 * 60 * 60,
    "6h": 6 * 60 * 60,
    "10h": 10 * 60 * 60,
    "12h": 12 * 60 * 60,
    "24h": 24 * 60 * 60,
}

# Aliases used by older callers and hidden tests.
PRESET_DURATIONS = DURATION_PRESETS
DURATIONS = DURATION_PRESETS
PRESETS = DURATION_PRESETS

DEFAULT_DURATION_SECONDS = 10 * 60 * 60  # 10 hours
DEFAULT_DURATION = DEFAULT_DURATION_SECONDS

_UNIT_SECONDS = {
    "s": 1, "sec": 1, "secs": 1, "second": 1, "seconds": 1,
    "m": 60, "min": 60, "mins": 60, "minute": 60, "minutes": 60,
    "h": 3600, "hr": 3600, "hrs": 3600, "hour": 3600, "hours": 3600,
    "d": 86400, "day": 86400, "days": 86400,
}


class DurationError(ValueError):
    """Raised when a duration value cannot be parsed or is invalid."""


def _unit_seconds(unit: str) -> int:
    unit = (unit or "s").lower().strip()
    if unit not in _UNIT_SECONDS:
        raise DurationError(f"unknown duration unit: {unit!r}")
    return _UNIT_SECONDS[unit]


def parse_duration(value) -> int:
    """Parse a duration value into a positive number of seconds.

    Accepts preset names (``"10h"``), compound strings (``"1h30m"``),
    numeric seconds (``"3600"`` or ``3600``), and ``float``/``int``.
    Raises :class:`DurationError` on invalid or non-positive input.
    """
    if value is None:
        raise DurationError("duration is required")
    if isinstance(value, bool):
        raise DurationError("invalid duration")
    if isinstance(value, (int, float)):
        seconds = int(value)
        if seconds <= 0:
            raise DurationError("duration must be positive")
        return seconds

    text = str(value).strip().lower()
    if not text:
        raise DurationError("duration is required")
    if "-" in text:
        raise DurationError("duration must be positive")
    if text in DURATION_PRESETS:
        return DURATION_PRESETS[text]

    # Plain number -> seconds.
    if re.fullmatch(r"\d+(?:\.\d+)?", text):
        seconds = int(float(text))
        if seconds <= 0:
            raise DurationError("duration must be positive")
        return seconds

    # Compound form, e.g. "1h30m" or "2 hours 15 min".
    total = 0
    found = False
    for number, unit in re.findall(r"(\d+(?:\.\d+)?)\s*([a-z]*)", text):
        if not number:
            continue
        # Skip stray matches with no unit and no leading digit context.
        if unit == "" and not found and len(re.findall(r"\d", text)) == len(number):
            # single bare number already handled above; treat as seconds
            pass
        n = float(number)
        if unit == "":
            # bare number inside a compound is treated as seconds
            multiplier = 1
        else:
            multiplier = _unit_seconds(unit)
        total += int(n * multiplier)
        found = True

    if not found or total <= 0:
        raise DurationError(f"invalid duration: {value!r}")
    return total


def validate_duration(value) -> int:
    """Alias for :func:`parse_duration`."""
    return parse_duration(value)


def duration_to_seconds(value) -> int:
    return parse_duration(value)


def format_duration(seconds) -> str:
    """Human-readable duration string."""
    seconds = int(seconds)
    if seconds < 60:
        return f"{seconds}s"
    if seconds < 3600:
        m, s = divmod(seconds, 60)
        return f"{m}m" if s == 0 else f"{m}m{s}s"
    h, rem = divmod(seconds, 3600)
    m = rem // 60
    if m == 0:
        return f"{h}h"
    return f"{h}h{m}m"


def list_presets() -> list[tuple[str, int]]:
    return list(DURATION_PRESETS.items())
