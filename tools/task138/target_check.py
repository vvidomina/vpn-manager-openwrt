#!/usr/bin/env python3
"""Run the Task 138 corpus through the installed AX3000T manager.

The script uses only the installed ubus API and the approved test sources. It
does not modify product storage directly. Generated test credentials are the
only credentials in the corpus.
"""

import base64
import hashlib
import json
import os
import shlex
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent
CORPUS = ROOT / "corpus" / "fixtures.json"
HOST = "root@192.168.1.1"
KEY = os.environ.get("TASK138_KEY", "/tmp/vpm138-key")
BASE = "/tmp/vpm138-fixtures"
URL_DIR = BASE + "/url"
URL_FILE = URL_DIR + "/current.json"
HTTP_PORT = "18080"
BASE_HASHES = None
SESSION = None
HTTP_PID = None
SECRET_KEYS = {
    "uuid", "password", "public_key", "short_id", "encryption",
    "hysteria_auth", "ech_config_list", "pinned_peer_cert_sha256",
}


def ssh(command, data=None, check=True):
    cmd = ["ssh", "-i", KEY, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
           "-o", "StrictHostKeyChecking=accept-new", HOST, command]
    proc = subprocess.run(cmd, input=data, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE)
    if check and proc.returncode != 0:
        raise RuntimeError(
            f"ssh failed ({proc.returncode}) for {command!r}: "
            f"{proc.stderr.decode('utf-8', 'replace')[:500]}")
    return proc


def upload(path, data):
    if isinstance(data, str):
        data = data.encode()
    ssh("cat > " + shlex.quote(path), data=data)


def ubus_call(obj, method, args):
    body = json.dumps(args, separators=(",", ":"))
    proc = ssh(f"ubus call {obj} {method} {shlex.quote(body)}", check=False)
    out = proc.stdout.decode("utf-8", "replace").strip()
    if proc.returncode != 0:
        msg = (proc.stderr or proc.stdout).decode("utf-8", "replace").strip()
        raise UbusError(msg[:1000])
    if not out:
        return {}
    try:
        data = json.loads(out)
    except json.JSONDecodeError:
        raise RuntimeError(f"non-JSON ubus reply from {obj}.{method}: {out[:300]}")
    if isinstance(data, dict) and str(data.get("code", "")).startswith("VM_ERR_"):
        raise UbusError(f"{data['code']}: {data.get('message', '')}")
    return data


class UbusError(Exception):
    pass


def open_session():
    global SESSION
    res = ubus_call("session", "create", {})
    SESSION = res["ubus_rpc_session"]
    methods = {
        "vpnmanager": ["status"],
        "vpnmanager.subscriptions": ["list", "preview", "confirm", "cancel_preview",
                                     "update", "report", "remove", "get_autoupdate"],
        "vpnmanager.servers": ["list", "get"],
        "vpnmanager.operation": ["status"],
    }
    objects = [[obj, m] for obj, names in methods.items() for m in names]
    ubus_call("session", "grant", {"ubus_rpc_session": SESSION, "scope": "ubus",
                                   "objects": objects})


def close_session():
    if SESSION:
        try:
            ubus_call("session", "destroy", {"ubus_rpc_session": SESSION})
        except Exception:
            pass


def api(obj, method, **kwargs):
    args = {"ubus_rpc_session": SESSION}
    args.update(kwargs)
    return ubus_call(obj, method, args)


def state_hashes():
    out = ssh("sha256sum /etc/vpnmanager/settings.json /etc/vpnmanager/servers.json "
              "/etc/vpnmanager/subscriptions.json /etc/vpnmanager/profiles.json "
              "/etc/vpnmanager/assignments.json").stdout.decode()
    result = {}
    for line in out.splitlines():
        digest, path = line.split(None, 1)
        result[path.strip()] = digest
    return result


def check(condition, message):
    if not condition:
        raise AssertionError(message)


def document_bytes(f):
    if f.get("deep"):
        return (b"[" * 40) + (b"]" * 40)
    if f.get("oversize"):
        return b'{"protocol":"vless","settings":{"vnext":[]},"padding":"' + b"a" * ((1 << 20) + 1) + b'"}'
    if f.get("raw_hex"):
        return bytes.fromhex(f["raw_hex"])
    if f.get("raw"):
        return f["raw"].encode()
    return json.dumps(f["doc"], separators=(",", ":")).encode()


def read_subscriptions_file():
    out = ssh("cat /etc/vpnmanager/subscriptions.json").stdout
    return json.loads(out)


def subscription_source(sub_id):
    doc = read_subscriptions_file()
    for sub in doc.get("subscriptions", []):
        if sub.get("id") == sub_id:
            return doc, sub
    raise AssertionError(f"subscription {sub_id} missing")


def servers_for(sub_id):
    return api("vpnmanager.servers", "list", subscription_id=sub_id)["items"]


def compare_view(fixture_id, got, expected):
    check(len(got) >= len(expected),
          f"{fixture_id}: got {len(got)} servers, expected {len(expected)}")
    for index, item in enumerate(expected):
        server = got[index]
        for key, value in item.items():
            if key in SECRET_KEYS:
                continue
            actual = server.get(key)
            if actual != value:
                raise AssertionError(
                    f"{fixture_id}[{index}]: field {key}={actual!r}, expected {value!r}")
        for key in ("protocol", "host", "port", "transport", "security", "name"):
            check(key in item, f"{fixture_id}: expected model has no {key}")
        check(server.get("has_credentials") is True,
              f"{fixture_id}: has_credentials is not true")


def preview(source, name, restricted=False, **extra):
    args = {"name": name, "restricted": restricted}
    args.update(source)
    args.update(extra)
    return api("vpnmanager.subscriptions", "preview", **args)


def cancel(preview_id):
    api("vpnmanager.subscriptions", "cancel_preview", preview_id=preview_id)


def confirm(preview_id, partial=False):
    return api("vpnmanager.subscriptions", "confirm", preview_id=preview_id,
               allow_partial=partial)


def remove(sub_id):
    api("vpnmanager.subscriptions", "remove", id=sub_id, confirm=True)


def wait_operation(op_id, timeout=20):
    deadline = time.time() + timeout
    while time.time() < deadline:
        st = api("vpnmanager.operation", "status", op_id=op_id)
        if st.get("state") in ("completed", "failed"):
            return st
        time.sleep(0.2)
    raise AssertionError(f"operation {op_id} did not finish")


def import_file_text(fixture_id, text, expect_format, expected, partial=False):
    path = f"{BASE}/uri-{fixture_id}.txt"
    upload(path, text)
    p = preview({"file": path}, "T138 " + fixture_id)
    check(p["format"] == expect_format,
          f"{fixture_id}: preview format {p['format']} != {expect_format}")
    check(p["accepted"] == len(expected),
          f"{fixture_id}: preview accepted {p['accepted']} != {len(expected)}")
    if p["rejected_count"]:
        cancel(p["preview_id"])
        raise AssertionError(f"{fixture_id}: unexpected preview rejection")
    sub = confirm(p["preview_id"], partial=partial)
    check(sub["report"]["accepted"] == len(expected),
          f"{fixture_id}: confirm accepted {sub['report']['accepted']}")
    got = servers_for(sub["id"])
    check(len(got) == len(expected),
          f"{fixture_id}: persisted server count {len(got)}")
    compare_view(fixture_id, got, expected)
    if len(expected) > 1:
        for item in got[1:]:
            check(any(item["name"] == e["name"] for e in expected),
                  f"{fixture_id}: unexpected server {item['name']}")
    remove(sub["id"])
    ssh("rm -f " + shlex.quote(path))
    return "PASS"


def import_json(fixture_id, raw, expected, partial=False):
    p = preview({"json": raw.decode("utf-8", "strict")}, "T138 " + fixture_id)
    check(p["format"].startswith("xray-json"),
          f"{fixture_id}: format {p['format']}")
    check(p["accepted"] == len(expected),
          f"{fixture_id}: preview accepted {p['accepted']} != {len(expected)}")
    check(p["rejected_count"] == (1 if partial else 0),
          f"{fixture_id}: preview rejected {p['rejected_count']}")
    sub = confirm(p["preview_id"], partial=partial)
    got = servers_for(sub["id"])
    check(len(got) == len(expected),
          f"{fixture_id}: persisted server count {len(got)}")
    compare_view(fixture_id, got, expected)
    remove(sub["id"])
    return "PASS"


def invalid_json(fixture_id, raw):
    path = f"{BASE}/bad-{fixture_id}.json"
    use_file = len(raw) > 200000
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        use_file = True
    if use_file:
        upload(path, raw)
        source = {"file": path}
    else:
        source = {"json": text}
    try:
        p = preview(source, "T138 " + fixture_id)
    except UbusError as exc:
        if use_file:
            ssh("rm -f " + shlex.quote(path))
        return "REJECTED", str(exc)[:160]
    if use_file:
        ssh("rm -f " + shlex.quote(path))
    check(p["accepted"] == 0 or p["rejected_count"] > 0,
          f"{fixture_id}: invalid JSON accepted")
    cancel(p["preview_id"])
    return ("REJECTED" if p["accepted"] == 0 else "PARTIAL"), \
        f"accepted={p['accepted']} rejected={p['rejected_count']}"


def invalid_uri(fixture_id, text, reason):
    path = f"{BASE}/bad-{fixture_id}.txt"
    upload(path, text)
    try:
        p = preview({"file": path}, "T138 " + fixture_id)
    except UbusError as exc:
        ssh("rm -f " + shlex.quote(path))
        return "REJECTED", str(exc)[:160]
    check(p["accepted"] == 0 and p["rejected_count"] == 1,
          f"{fixture_id}: accepted={p['accepted']} rejected={p['rejected_count']}")
    actual = p["rejections"][0]["reason"]
    check(reason in actual, f"{fixture_id}: reason {actual!r} lacks {reason!r}")
    cancel(p["preview_id"])
    ssh("rm -f " + shlex.quote(path))
    return "REJECTED", actual


def start_http():
    global HTTP_PID
    if HTTP_PID:
        return
    ssh(f"mkdir -p {shlex.quote(URL_DIR)}")
    existing = ssh(f"ps w | awk '/[u]httpd -p 127.0.0.1:{HTTP_PORT}/ {{print $1}}'"
                  ).stdout.decode().strip()
    if existing:
        raise AssertionError(f"test HTTP port already used by PID {existing}")
    ssh(f"uhttpd -p 127.0.0.1:{HTTP_PORT} -h {shlex.quote(URL_DIR)}")
    for _ in range(20):
        pid = ssh(f"ps w | awk '/[u]httpd -p 127.0.0.1:{HTTP_PORT}/ {{print $1}}'"
                  ).stdout.decode().strip()
        if pid:
            HTTP_PID = pid.split()[0]
            return
        time.sleep(0.2)
    raise AssertionError("test HTTP server did not start")


def stop_http():
    global HTTP_PID
    if not HTTP_PID:
        return
    ssh(f"kill {shlex.quote(HTTP_PID)}")
    for _ in range(20):
        check_pid = ssh(f"test ! -d /proc/{shlex.quote(HTTP_PID)}", check=False)
        if check_pid.returncode == 0:
            HTTP_PID = None
            return
        time.sleep(0.2)
    raise AssertionError(f"test HTTP PID {HTTP_PID} did not stop")


def static_json_check(name, source, fixture_id, first_doc, changed_doc,
                      expected_protocol, expected_host):
    upload(URL_FILE, first_doc if source == "url" else f"{BASE}/source.json")
    if source == "file":
        upload(f"{BASE}/source.json", first_doc)
    if source == "url":
        p = preview({"url": f"http://127.0.0.1:{HTTP_PORT}/current.json"}, "T138 " + name)
    else:
        p = preview({"file": f"{BASE}/source.json"}, "T138 " + name)
    check(p["accepted"] == 1, f"{name}: preview accepted={p['accepted']}")
    if source == "url":
        upload(URL_FILE, changed_doc)
        stop_http()
    else:
        upload(f"{BASE}/source.json", changed_doc)
        ssh(f"rm -f {BASE}/source.json")
    sub = confirm(p["preview_id"])
    got = servers_for(sub["id"])
    check(len(got) == 1, f"{name}: server count={len(got)}")
    check(got[0]["protocol"] == expected_protocol and got[0]["host"] == expected_host,
          f"{name}: confirmed content is not the staged content: {got[0]}")
    _, stored = subscription_source(sub["id"])
    check("url" not in stored or not stored.get("url"), f"{name}: URL source persisted")
    check("file" not in stored or not stored.get("file"), f"{name}: file source persisted")
    before = servers_for(sub["id"])
    op = api("vpnmanager.subscriptions", "update", id=sub["id"])
    st = wait_operation(op["op_id"])
    check(st["state"] == "failed", f"{name}: update state={st['state']}")
    check("no update source" in st.get("error", ""), f"{name}: update error={st.get('error')}")
    check("VM_ERR_VALIDATION" in st.get("error", ""), f"{name}: error code is not validation")
    after = servers_for(sub["id"])
    check(before == after, f"{name}: failed update changed servers")
    remove(sub["id"])
    return "PASS"


def ordinary_uri_update(source):
    name = "T138 URI source " + source
    first = ("vless://11111111-1111-1111-1111-111111111111@uri-a.example:443"
             "?type=tcp&security=tls&sni=uri-a.example#URI-A")
    second = ("vless://11111111-1111-1111-1111-111111111111@uri-b.example:443"
              "?type=tcp&security=tls&sni=uri-b.example#URI-B")
    if source == "url":
        start_http()
        upload(URL_FILE, first)
        p = preview({"url": f"http://127.0.0.1:{HTTP_PORT}/current.json"}, name)
    else:
        upload(f"{BASE}/source.txt", first)
        p = preview({"file": f"{BASE}/source.txt"}, name)
    check(p["accepted"] == 1, f"{name}: preview accepted={p['accepted']}")
    sub = confirm(p["preview_id"])
    _, stored = subscription_source(sub["id"])
    key = "url" if source == "url" else "file"
    check(bool(stored.get(key)), f"{name}: source metadata missing")
    if source == "url":
        upload(URL_FILE, second)
    else:
        upload(f"{BASE}/source.txt", second)
    op = api("vpnmanager.subscriptions", "update", id=sub["id"])
    st = wait_operation(op["op_id"])
    check(st["state"] == "completed", f"{name}: update state={st['state']} error={st.get('error')}")
    got = servers_for(sub["id"])
    check(len(got) == 1 and got[0]["host"] == "uri-b.example",
          f"{name}: update did not publish changed URI content: {got}")
    remove(sub["id"])
    if source == "file":
        ssh(f"rm -f {BASE}/source.txt")
    return "PASS"


def main():
    global BASE_HASHES
    data = json.loads(CORPUS.read_text())
    ssh(f"rm -rf {BASE}; mkdir -p {URL_DIR}")
    open_session()
    results = {}
    try:
        # Invalid inputs must leave every persistent product file unchanged.
        BASE_HASHES = state_hashes()
        for f in data["invalid_uri"]:
            print("running", f["id"], flush=True)
            status, detail = invalid_uri(f["id"], f["input"], f["reason"])
            results[f["id"]] = [status, detail]
        for f in data["invalid_json"]:
            print("running", f["id"], flush=True)
            status, detail = invalid_json(f["id"], document_bytes(f))
            results[f["id"]] = [status, detail]
        check(state_hashes() == BASE_HASHES,
              "invalid imports changed persistent product state")
        print(f"invalid imports: {len(results)} PASS, state unchanged")

        # Valid URI fixtures through preview/confirm and the installed manager.
        for f in data["valid_uri"]:
            print("running", f["id"], flush=True)
            status = import_file_text(f["id"], f["input"], "uri", f["expect"])
            results[f["id"]] = [status, "typed model and API fields match"]
        print(f"valid URI: {len(data['valid_uri'])} PASS")

        # Valid JSON through the pasted path.
        for f in data["valid_json"]:
            print("running", f["id"], flush=True)
            raw = document_bytes(f)
            status = import_json(f["id"], raw, f["expect"], partial=bool(f.get("allow_rejected")))
            results[f["id"]] = [status, "typed model and API fields match"]
        print(f"valid JSON (pasted): {len(data['valid_json'])} PASS")

        # File JSON path, including source replacement before confirmation.
        f = next(x for x in data["valid_json"] if x["id"] == "J-MULTI-01")
        upload(f"{BASE}/full.json", document_bytes(f))
        p = preview({"file": f"{BASE}/full.json"}, "T138 J-FILE")
        check(p["accepted"] == 4 and p["ignored_sections"],
              f"J-FILE: preview accepted={p['accepted']} ignored={p['ignored_sections']}")
        sub = confirm(p["preview_id"])
        got = servers_for(sub["id"])
        check(len(got) == 4, f"J-FILE: server count={len(got)}")
        compare_view("J-FILE", got, f["expect"])
        remove(sub["id"])
        results["J-FILE"] = ["PASS", "file JSON preview/confirm"]
        print("valid JSON (file): PASS")

        # URL JSON path.
        start_http()
        f = next(x for x in data["valid_json"] if x["id"] == "J-HY2-01")
        upload(URL_FILE, document_bytes(f))
        p = preview({"url": f"http://127.0.0.1:{HTTP_PORT}/current.json"}, "T138 J-URL")
        check(p["accepted"] == 1, f"J-URL: preview accepted={p['accepted']}")
        sub = confirm(p["preview_id"])
        got = servers_for(sub["id"])
        check(got and got[0]["protocol"] == "hysteria", f"J-URL: {got}")
        remove(sub["id"])
        results["J-URL"] = ["PASS", "URL JSON preview/confirm"]
        print("valid JSON (URL): PASS")

        # The URL and file JSON source must be static and use the previewed set.
        start_http()
        hy = next(x for x in data["valid_json"] if x["id"] == "J-HY2-01")
        vl = next(x for x in data["valid_json"] if x["id"] == "J-VLESS-01")
        results["STATIC-URL"] = [static_json_check(
            "STATIC-URL", "url", "J-HY2-01", document_bytes(hy), document_bytes(vl),
            "hysteria", "json-hy.example"), "static URL JSON"]
        results["STATIC-FILE"] = [static_json_check(
            "STATIC-FILE", "file", "J-VLESS-01", document_bytes(vl), document_bytes(hy),
            "vless", "json-reality.example"), "static file JSON"]
        # Pasted JSON is static too.
        p = preview({"json": document_bytes(hy).decode()}, "T138 STATIC-PASTE")
        sub = confirm(p["preview_id"])
        op = api("vpnmanager.subscriptions", "update", id=sub["id"])
        st = wait_operation(op["op_id"])
        check(st["state"] == "failed" and "no update source" in st.get("error", ""),
              f"STATIC-PASTE: {st}")
        remove(sub["id"])
        results["STATIC-PASTE"] = ["PASS", "pasted JSON is static"]

        # Ordinary URI subscriptions keep their source and update normally.
        results["URI-UPDATE-URL"] = [ordinary_uri_update("url"), "URL source retained"]
        results["URI-UPDATE-FILE"] = [ordinary_uri_update("file"), "file source retained"]

        marker = ssh("grep -q TASK138_RAW_DO_NOT_STORE /etc/vpnmanager/*.json",
                     check=False)
        check(marker.returncode != 0, "raw JSON marker persisted")
        print("static JSON and URI update paths: PASS")
    finally:
        stop_http()
        close_session()
        ssh(f"rm -rf {BASE}", check=False)

    out = ROOT / "corpus" / "target-results.json"
    out.write_text(json.dumps(results, indent=2, sort_keys=True) + "\n")
    print(f"target result: PASS ({len(results)} entries)")
    print(f"results: {out}")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        import traceback
        traceback.print_exc()
        print(f"FAIL: {exc}", file=sys.stderr)
        sys.exit(1)
