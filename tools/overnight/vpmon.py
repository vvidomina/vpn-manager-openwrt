#!/usr/bin/env python3
"""Entry point for the overnight VPN tunnel integration test runner."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

from vpmon.cli import main  # noqa: E402

if __name__ == "__main__":
    raise SystemExit(main())
