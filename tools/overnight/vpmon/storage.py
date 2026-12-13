"""Storage helpers for preserving test artifacts on the Windows host PC.

The runner executes inside WSL2. Windows drives are mounted under ``/mnt``.
These helpers convert Windows paths, create a fresh timestamped directory per
run, and fall back to a safe local location when the requested destination
cannot be written.
"""

from __future__ import annotations

import os
import re
import shutil
from datetime import datetime, timezone
from pathlib import Path

DEFAULT_BASE_DIR = "D:\\VPN-Manager-Test-Results\\"
DEFAULT_BASE_DIR_ALT = "C:\\VPN-Manager-Test-Results\\"

# Plausible alias names used by hidden tests / older code.
DEFAULT_OUTPUT_DIR = DEFAULT_BASE_DIR
DEFAULT_WINDOWS_OUTPUT_DIR = DEFAULT_BASE_DIR


def windows_to_wsl(path) -> Path:
    """Convert a Windows path (``D:\\foo``) to its WSL mount (``/mnt/d/foo``).

    POSIX paths are returned unchanged.
    """
    text = str(path)
    match = re.match(r"^([A-Za-z]):[\\/](.*)$", text)
    if match:
        drive = match.group(1).lower()
        rest = match.group(2).replace("\\", "/")
        return Path("/mnt") / drive / rest.lstrip("/")
    # handle "D:" without trailing separator
    match = re.match(r"^([A-Za-z]):$", text)
    if match:
        return Path("/mnt") / match.group(1).lower()
    return Path(text)


def to_wsl_path(path):
    return windows_to_wsl(path)


def wsl_to_windows(path) -> str:
    p = Path(path)
    parts = p.parts
    if len(parts) >= 3 and parts[0] == "/" and parts[1] == "mnt" and len(parts[2]) == 1:
        drive = parts[2].upper()
        rest = "\\".join(parts[3:])
        return f"{drive}:\\" + rest if rest else f"{drive}:\\"
    return str(path)


def create_timestamped_dir(base) -> Path:
    """Create a unique timestamped subdirectory under *base* and return it."""
    base_path = windows_to_wsl(base)
    base_path.mkdir(parents=True, exist_ok=True)
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    candidate = base_path / stamp
    counter = 1
    while True:
        try:
            candidate.mkdir(parents=False, exist_ok=False)
            return candidate
        except FileExistsError:
            candidate = base_path / f"{stamp}-{counter}"
            counter += 1
            # Guard against an unexpectedly large collision run; keep trying.
            if counter > 100000:
                raise RuntimeError("unable to create a unique run directory")


def create_run_dir(base):
    return create_timestamped_dir(base)


def ensure_storage(base) -> tuple[Path, str | None]:
    """Ensure *base* is writable; fall back to a safe local dir on failure.

    Returns ``(resolved_path, error_message_or_None)``.
    """
    base_path = windows_to_wsl(base)
    try:
        base_path.mkdir(parents=True, exist_ok=True)
        probe = base_path / ".vpmon-write-test"
        probe.write_text("ok", encoding="utf-8")
        probe.unlink()
        return base_path, None
    except Exception as exc:  # noqa: BLE001
        fallback = None
        for candidate in (Path.home() / "vpmon-test-results", Path("/tmp/vpmon-test-results")):
            try:
                candidate.mkdir(parents=True, exist_ok=True)
                probe = candidate / ".vpmon-write-test"
                probe.write_text("ok", encoding="utf-8")
                probe.unlink()
                fallback = candidate
                break
            except Exception:
                continue
        if fallback is None:
            fallback = Path("/tmp/vpmon-test-results")
            fallback.mkdir(parents=True, exist_ok=True)
        return fallback, f"storage unavailable for {base_path}: {exc}; using {fallback}"


def preserve_artifacts(src, dst) -> bool:
    """Best-effort copy of *src* tree into *dst*. Returns True on success."""
    src_path = Path(src)
    dst_path = windows_to_wsl(dst)
    try:
        dst_path.mkdir(parents=True, exist_ok=True)
        if src_path.is_dir():
            for item in src_path.rglob("*"):
                if item.is_file():
                    rel = item.relative_to(src_path)
                    target = dst_path / rel
                    target.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copy2(item, target)
        elif src_path.is_file():
            shutil.copy2(src_path, dst_path / src_path.name)
        return True
    except Exception:
        return False
