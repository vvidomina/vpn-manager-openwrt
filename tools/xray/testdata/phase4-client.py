#!/usr/bin/env python3
"""Add the isolated test harness parts to a compiler-generated client config.

This script is test-only. It adds a loopback SOCKS inbound and the Task 78 test
certificate trust. The compiler itself never adds an inbound.
"""
import json
import sys

src, dst, socks_port, cert = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4]
with open(src, encoding="utf-8") as f:
    cfg = json.load(f)

cfg["inbounds"] = [{
    "tag": "test-socks",
    "listen": "127.0.0.1",
    "port": socks_port,
    "protocol": "socks",
    "settings": {"auth": "noauth", "udp": False},
}]
for outbound in cfg.get("outbounds", []):
    tls = outbound.get("streamSettings", {}).get("tlsSettings")
    if tls is not None:
        tls["certificates"] = [{"usage": "verify", "certificateFile": cert}]

with open(dst, "w", encoding="utf-8") as f:
    json.dump(cfg, f, indent=2)
