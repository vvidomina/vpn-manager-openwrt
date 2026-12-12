"""Evidence package: manifest, final scan and archive.

The archive is created only after the final secret-leak scan passes. A failed
scan leaves the readable files in place, writes `SANITIZATION-FAILED.json` and
does not produce a transferable archive.
"""

from __future__ import annotations

import hashlib
import json
import tarfile
from pathlib import Path

from .redact import SanitizationError, assert_clean, sanitize_obj
from .runner import evidence_files, file_sha256


def _write_json(path: Path, document: object) -> None:
    path.write_text(
        json.dumps(sanitize_obj(document), indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )


def build_manifest(out_dir: Path, summary: dict, config: dict, archive: str = "") -> dict:
    files = []
    for path in evidence_files(out_dir):
        files.append(
            {
                "path": str(path.relative_to(out_dir)).replace("\\", "/"),
                "bytes": path.stat().st_size,
                "sha256": file_sha256(path),
            }
        )
    manifest = {
        "schema": 1,
        "runner_version": config.get("version"),
        "started_at": summary.get("started_at"),
        "finished_at": summary.get("finished_at"),
        "file_count": len(files),
        "files": files,
        "archive": archive,
        "sanitization": "pending final scan",
    }
    return manifest


def scan_package(out_dir: Path) -> dict:
    files = evidence_files(out_dir)
    try:
        assert_clean([str(path) for path in files])
    except SanitizationError as exc:
        return {
            "ok": False,
            "scanned": len(files),
            "findings": [finding.describe() for finding in exc.findings],
        }
    except OSError as exc:
        # An unreadable file cannot be proven clean, so the package is blocked.
        return {
            "ok": False,
            "scanned": len(files),
            "findings": [],
            "error": f"cannot read a package file: {exc.strerror or 'I/O error'}",
        }
    return {"ok": True, "scanned": len(files), "findings": []}


def create_archive(out_dir: Path) -> tuple[str, str]:
    name = "evidence.tar.gz"
    target = out_dir / name
    with tarfile.open(target, "w:gz") as archive:
        for path in evidence_files(out_dir):
            archive.add(path, arcname=str(path.relative_to(out_dir)).replace("\\", "/"))
    digest = hashlib.sha256(target.read_bytes()).hexdigest()
    return name, digest


def finalize_package(out_dir: Path, summary: dict, config: dict, report_text: str) -> dict:
    """Write the report, scan, and archive only when the scan passes."""
    out_dir = Path(out_dir)
    (out_dir / "report.md").write_text(report_text, encoding="utf-8")

    first_scan = scan_package(out_dir)
    manifest = build_manifest(out_dir, summary, config)
    manifest["sanitization"] = "PASS" if first_scan["ok"] else "FAIL"
    _write_json(out_dir / "manifest.json", manifest)

    final_scan = scan_package(out_dir)
    _write_json(out_dir / "scan.json", final_scan)

    result = {
        "ok": final_scan["ok"],
        "scanned": final_scan["scanned"],
        "findings": final_scan["findings"],
        "archive": "",
        "archive_sha256": "",
    }
    if final_scan["ok"]:
        name, digest = create_archive(out_dir)
        result["archive"] = name
        result["archive_sha256"] = digest
        _write_json(
            out_dir / "PACKAGE-READY.json",
            {
                "ready": True,
                "archive": name,
                "archive_sha256": digest,
                "files": manifest["file_count"],
                "sanitization": "PASS",
            },
        )
    else:
        # A stale archive from an earlier run must not survive a failed scan.
        for stale in (out_dir / "evidence.tar.gz", out_dir / "PACKAGE-READY.json"):
            if stale.exists():
                stale.unlink()
        _write_json(
            out_dir / "SANITIZATION-FAILED.json",
            {
                "ready": False,
                "reason": "secret-leak scan failed",
                "findings": final_scan["findings"],
                "note": "no archive was created; do not transfer this directory",
            },
        )
    return result
