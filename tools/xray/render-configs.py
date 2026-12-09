#!/usr/bin/env python3
"""Render the committed test-config templates into loopback-only configs.

Secrets (UUIDs, passwords, REALITY keys, TLS certificates, WireGuard keys) are
 generated locally at render time and never committed. By default every listener
 is bound to 127.0.0.1 and every client dials 127.0.0.1, so no config can reach
 beyond the loopback interface.

The two addresses can be changed explicitly, which is only needed for the Stage-2
router test where the server runs in WSL2 and the client runs on the device:

  --bind ADDR           address the server-role inbounds listen on (default
                        127.0.0.1). A wildcard address is refused, so a config
                        can never listen on 0.0.0.0.
  --server-addr ADDR    address the client-role outbounds dial (default
                        127.0.0.1).
  --inline-client-certs embed the generated test certificate in the client
                        configs instead of referencing its file, so a client
                        config copied to another host needs no extra file.

The scenario list and the ports come from matrix.json, which is also the source
of truth for verify-configs.sh and host-tests.sh. A scenario declared there but
missing its template is a hard failure, so a mandatory config cannot silently
disappear from the matrix.

Usage: render-configs.py --work-dir DIR --xray BIN --templates DIR [--matrix FILE]
                        [--bind ADDR] [--server-addr ADDR] [--inline-client-certs]

Directory safety: the output and secrets directories are reused only when they
carry this task's ownership marker. Only files this tool generates (JSON
configs, the marker, and the TLS key pair) are ever removed; anything else stops
the run instead of being deleted.
"""

import argparse
import base64
import ipaddress
import json
import os
import pathlib
import secrets
import subprocess
import uuid

SERVER_NAME = "localhost"
OWNER_MARKER = ".task78-owner"
OWNER_TAG = "task78-owner-v1"
TLS_FILES = ("tls-cert.pem", "tls-key.pem")


def fail(message):
    raise SystemExit("FAIL: " + message)


def validate_address(value, flag):
    """Return a concrete unicast IPv4 address or stop the run.

    A wildcard (0.0.0.0), broadcast, multicast or non-IPv4 value is refused, so an
    opt-in bind can never produce a config that listens on every interface.
    """
    try:
        addr = ipaddress.ip_address(value)
    except ValueError:
        fail(f"{flag} {value!r} is not an IP address")
    if addr.version != 4:
        fail(f"{flag} {value} is not IPv4; these test configs are IPv4-only")
    if addr.is_unspecified or addr.is_multicast or addr.is_reserved or str(addr) == "255.255.255.255":
        fail(f"{flag} {value} is not a usable unicast address")
    return str(addr)


def inline_certificate(doc, cert):
    """Replace certificateFile references with the inline PEM content.

    A Stage-2 client config is copied to the router, where the generated
    certificate file does not exist; embedding it keeps the config self-contained
    and keeps the prepared test directory at its four known files.
    """
    pem = cert.read_text(encoding="utf-8").splitlines()
    inlined = 0
    for outbound in doc.get("outbounds") or []:
        tls = ((outbound.get("streamSettings") or {}).get("tlsSettings")) or {}
        for entry in tls.get("certificates") or []:
            if "certificateFile" in entry:
                del entry["certificateFile"]
                entry["certificate"] = pem
                inlined += 1
    return inlined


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


def require_owned_dir(path, keep=()):
    """Make `path` usable without destroying anything this task did not create.

    * absent      -> created and marked;
    * ours        -> stale generated files removed one by one, never the directory;
    * unknown     -> hard stop, nothing deleted.
    """
    if path.exists():
        if path.is_symlink():
            fail(f"{path} is a symbolic link; refusing to write through it")
        if not path.is_dir():
            fail(f"{path} exists and is not a directory")
        marker = path / OWNER_MARKER
        tag = marker.read_text(encoding="utf-8").strip() if marker.is_file() else ""
        if tag != OWNER_TAG:
            fail(
                f"{path} exists and has no task-78 ownership marker; it was not "
                "created by this tool. Move it aside and re-run; nothing was deleted."
            )
        for child in sorted(path.iterdir()):
            if child.name == OWNER_MARKER:
                continue
            if child.is_file() and child.name in keep:
                continue
            if child.is_file() and child.suffix == ".json":
                child.unlink()
                continue
            fail(
                f"{path} contains {child.name!r}, which this task did not create; "
                "refusing to delete it"
            )
    else:
        path.mkdir(parents=True)
    (path / OWNER_MARKER).write_text(OWNER_TAG + "\n", encoding="utf-8")


def make_cert(secrets_dir):
    cert = secrets_dir / "tls-cert.pem"
    key = secrets_dir / "tls-key.pem"
    if not cert.exists() or not key.exists():
        run([
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
            # The certificate must outlive the test programme, not one day of
            # it: a two-day validity made every TLS scenario fail three days
            # after the fixtures were rendered (Task 103-Final finding).
            "-keyout", str(key), "-out", str(cert), "-days", "30",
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
    ap.add_argument("--matrix", default=str(pathlib.Path(__file__).with_name("matrix.json")))
    ap.add_argument("--bind", default="127.0.0.1",
                    help="address the server-role inbounds listen on")
    ap.add_argument("--server-addr", default="127.0.0.1",
                    help="address the client-role outbounds dial")
    ap.add_argument("--inline-client-certs", action="store_true",
                    help="embed the test certificate in client configs")
    args = ap.parse_args()
    bind = validate_address(args.bind, "--bind")
    server_addr = validate_address(args.server_addr, "--server-addr")

    work = pathlib.Path(args.work_dir)
    templates = pathlib.Path(args.templates)
    matrix = json.loads(pathlib.Path(args.matrix).read_text(encoding="utf-8"))
    scenarios = matrix["config_scenarios"]

    secrets_dir = work / "secrets"
    out_server = work / "configs" / "server"
    out_client = work / "configs" / "client"
    require_owned_dir(secrets_dir, keep=TLS_FILES)
    require_owned_dir(out_server)
    require_owned_dir(out_client)

    cert, key = make_cert(secrets_dir)
    reality_private, reality_public = reality_keys(args.xray)

    common = {
        "UUID": str(uuid.uuid4()),
        "PASSWORD": secrets.token_urlsafe(18),
        "SOCKS_USER": "task78",
        "HY_AUTH": str(uuid.uuid4()),
        "MASQ_PORT": str(matrix["masq_port"]),
        "MASQ_TLS_PORT": str(matrix["masq_tls_port"]),
        "SERVER_NAME": SERVER_NAME,
        "BIND": bind,
        "SERVER_ADDR": server_addr,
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
    for scenario in scenarios:
        name = scenario["id"]
        server_port = scenario.get("server_port")
        socks_port = scenario.get("client_socks_port")
        for role in scenario["roles"]:
            out_dir = out_server if role == "server" else out_client
            port = server_port if role == "server" else socks_port
            if port is None:
                fail(f"matrix.json declares the {role} role for '{name}' without a port")
            src = templates / f"{name}.{role}.json"
            if not src.is_file():
                fail(
                    f"matrix.json declares {role} config for '{name}' but "
                    f"{src.name} is missing; the mandatory matrix is incomplete"
                )
            text = src.read_text(encoding="utf-8")
            # The client must dial the scenario's server port, not its own SOCKS port.
            values = dict(common, PORT=str(server_port or port), SOCKS_PORT=str(socks_port or port))
            for token, value in values.items():
                text = text.replace("{{%s}}" % token, value)
            if "{{" in text:
                raise SystemExit(f"FAIL: unresolved placeholder in {src}")
            doc = json.loads(text)  # syntax gate before Xray ever sees it
            if role == "client" and args.inline_client_certs:
                if inline_certificate(doc, cert):
                    text = json.dumps(doc, indent=2) + "\n"
            dst = out_dir / f"{name}.json"
            dst.write_text(text, encoding="utf-8")
            rendered.append(str(dst))

    for standalone in matrix.get("standalone_configs", []):
        src = templates / standalone["file"]
        if not src.is_file():
            fail(
                f"matrix.json declares standalone config {standalone['file']} but "
                "the template is missing; the mandatory matrix is incomplete"
            )
        extra = {"API_PORT": str(matrix["api_port"])}
        text = src.read_text(encoding="utf-8")
        for token, value in dict(common, **extra).items():
            text = text.replace("{{%s}}" % token, value)
        if "{{" in text:
            raise SystemExit(f"FAIL: unresolved placeholder in {src}")
        json.loads(text)
        out_dir = out_server if standalone.get("role", "server") == "server" else out_client
        dst = out_dir / standalone["file"]
        dst.write_text(text, encoding="utf-8")
        rendered.append(str(dst))

    # A template that the matrix does not declare is dead weight: report it so
    # the matrix and the directory cannot drift apart silently.
    declared = {f"{s['id']}.{role}" for s in scenarios for role in s["roles"]}
    declared |= {s["file"].removesuffix(".json") for s in matrix.get("standalone_configs", [])}
    for src in sorted(templates.glob("*.json")):
        if src.name.removesuffix(".json") not in declared:
            print(f"WARNING: template {src.name} is not declared in matrix.json", flush=True)

    print(f"rendered {len(rendered)} configs (server bind {bind}, client dial {server_addr})")
    for path in rendered:
        print("  " + path)


if __name__ == "__main__":
    main()
