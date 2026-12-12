"""Append-only event timeline (events.jsonl)."""

from __future__ import annotations

import json
import os
from datetime import datetime, timezone
from pathlib import Path

from .redact import sanitize_obj


def utc_now() -> datetime:
    return datetime.now(timezone.utc)


def iso(moment: datetime) -> str:
    return moment.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"


class EventRecorder:
    """Writes one JSON object per line and flushes every record.

    Every record passes through structured redaction before it is written, so a
    caller cannot persist a secret by accident. The file is opened in append
    mode: an interrupted run leaves a readable prefix.
    """

    def __init__(self, path: str | os.PathLike[str], clock=utc_now):
        self.path = Path(path)
        self.path.parent.mkdir(parents=True, exist_ok=True)
        self._clock = clock
        self._seq = 0
        self._handle = open(self.path, "a", encoding="utf-8", newline="\n")

    def record(self, event: str, **data: object) -> dict:
        self._seq += 1
        record = {
            "seq": self._seq,
            "ts": iso(self._clock()),
            "event": event,
            "data": sanitize_obj(data),
        }
        self._handle.write(json.dumps(record, sort_keys=True, ensure_ascii=True) + "\n")
        self._handle.flush()
        return record

    def close(self) -> None:
        if not self._handle.closed:
            self._handle.flush()
            self._handle.close()

    def __enter__(self) -> "EventRecorder":
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()


def read_events(path: str | os.PathLike[str]) -> list[dict]:
    events: list[dict] = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if line:
                events.append(json.loads(line))
    return events
