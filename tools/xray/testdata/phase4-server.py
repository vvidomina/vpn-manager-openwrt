#!/usr/bin/env python3
"""Point a Task 78 server fixture at the freshly generated harness certificate.

Test-only: the Task 78 fixture certificate expired, so the harness creates a
short-lived local certificate and rewrites only the two certificate paths.
"""
import json
import sys

src, dst, cert, key = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
with open(src, encoding="utf-8") as f:
    cfg = json.load(f)
for inbound in cfg.get("inbounds", []):
    tls = inbound.get("streamSettings", {}).get("tlsSettings")
    if tls is not None:
        for entry in tls.get("certificates", []):
            entry["certificateFile"] = cert
            entry["keyFile"] = key
with open(dst, "w", encoding="utf-8") as f:
    json.dump(cfg, f, indent=2)
