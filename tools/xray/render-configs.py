#!/usr/bin/env python3
"""Render the committed test-config templates into loopback-only configs.

Secrets (UUIDs, passwords, REALITY keys, TLS certificates, WireGuard keys) are
generated locally at render time and never committed. Every listener is bound to
127.0.0.1; no config can reach beyond the loopback interface.

Usage: render-configs.py --work-dir DIR --xray BIN [--secrets-dir DIR]
"""

import argparse
import base64
import json
import os
import pathlib
import secrets
import shutil
import subprocess
import uuid

SERVER_NAME = "localhost"

# scenario -> (server port, client socks port); None means "no config for the role"
SCENARIOS = {
    "vless-reality-xhttp": (18443, 10801),
    "vless-reality-tcp-vision": (18444, 10802),
    "vless-tls-xhttp": (18445, 10803),
    "vless-grpc-tls": (18446, 10804),
    "vmess-ws-tls": (18447, 10805),
    "trojan-tls": (18448, 10806),
    "hysteria2": (18449, 10807),
    "shadowsocks": (18450, 10808),
    "socks": (18451, 10809),
    "http": (18452, 10810),
    "wireguard": (18453, 10811),
    "tproxy": (18454, None),
}
MASQ_PORT = 19090
MASQ_TLS_PORT = 19091
API_PORT = 18085


def run(cmd, **kw):
    return subprocess.run(cmd, check=True, capture_output=True, text=True, **kw)


def reality_keys(xray):
    out = run([xray, "x25519"]).stdout
    private = public = None
    for line in out.splitlines():
        if line.startswith("PrivateKey:"):
            private = line.split(":", 1)[1].strip()
        elif line.startswith("Password (PublicKey):"):
            public = line.split(":", 1)[1].strip()
    if not private or not public:
        raise SystemExit("FAIL: could not parse `xray x25519` output:\n" + out)
    return private, public


def make_cert(secrets_dir):
    cert = secrets_dir / "tls-cert.pem"
    key = secrets_dir / "tls-key.pem"
    if not cert.exists():
        run([
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
            "-keyout", str(key), "-out", str(cert), "-days", "2",
            "-subj", f"/CN={SERVER_NAME}",
            "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1",
        ])
    return cert, key


def wg_key():
    """32 random bytes, base64: valid-shaped WireGuard key material for a config check."""
    return base64.b64encode(os.urandom(32)).decode()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--work-dir", required=True)
    ap.add_argument("--xray", required=True)
    ap.add_argument("--templates", required=True)
    args = ap.parse_args()

    work = pathlib.Path(args.work_dir)
    templates = pathlib.Path(args.templates)
    secrets_dir = work / "secrets"
    out_server = work / "configs" / "server"
    out_client = work / "configs" / "client"
    for d in (secrets_dir, out_server, out_client):
        if d.exists():
            shutil.rmtree(d)
        d.mkdir(parents=True)

    cert, key = make_cert(secrets_dir)
    reality_private, reality_public = reality_keys(args.xray)

    common = {
        "UUID": str(uuid.uuid4()),
        "PASSWORD": secrets.token_urlsafe(18),
        "SOCKS_USER": "task78",
        "HY_AUTH": str(uuid.uuid4()),
        "MASQ_PORT": str(MASQ_PORT),
        "MASQ_TLS_PORT": str(MASQ_TLS_PORT),
        "SERVER_NAME": SERVER_NAME,
        "TLS_CERT": str(cert),
        "TLS_KEY": str(key),
        "REALITY_PRIVATE": reality_private,
        "REALITY_PUBLIC": reality_public,
        "SHORT_ID": secrets.token_hex(8),
        "XHTTP_PATH": "/task78-xhttp",
        "WS_PATH": "/task78-ws",
        "GRPC_SERVICE": "task78grpc",
        "WG_SECRET": wg_key(),
        "WG_PUBLIC": wg_key(),
    }

    rendered = []
    for name, (server_port, socks_port) in SCENARIOS.items():
        for role, port, out_dir in (
            ("server", server_port, out_server),
            ("client", socks_port, out_client),
        ):
            if port is None:
                continue
            src = templates / f"{name}.{role}.json"
            if not src.exists():
                continue
            text = src.read_text(encoding="utf-8")
            # The client must dial the scenario's server port, not its own SOCKS port.
            values = dict(common, PORT=str(server_port), SOCKS_PORT=str(port))
            for token, value in values.items():
                text = text.replace("{{%s}}" % token, value)
            if "{{" in text:
                raise SystemExit(f"FAIL: unresolved placeholder in {src}")
            json.loads(text)  # syntax gate before Xray ever sees it
            dst = out_dir / f"{name}.json"
            dst.write_text(text, encoding="utf-8")
            rendered.append(str(dst))

    # Standalone configs without a server/client pair (observatory API).
    standalone = {"observatory.json": {"API_PORT": "18085"}}
    for filename, extra in standalone.items():
        src = templates / filename
        if not src.exists():
            continue
        text = src.read_text(encoding="utf-8")
        for token, value in dict(common, **extra).items():
            text = text.replace("{{%s}}" % token, value)
        if "{{" in text:
            raise SystemExit(f"FAIL: unresolved placeholder in {src}")
        json.loads(text)
        dst = out_server / filename
        dst.write_text(text, encoding="utf-8")
        rendered.append(str(dst))

    print(f"rendered {len(rendered)} configs")
    for path in rendered:
        print("  " + path)


if __name__ == "__main__":
    main()
