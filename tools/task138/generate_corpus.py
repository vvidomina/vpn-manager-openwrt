#!/usr/bin/env python3
"""Generate the deterministic Task 138 protocol corpus.

The corpus uses invented credentials and non-production examples only. It is
the source of truth for the host verifier and the target API runner.
"""

import base64
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent
OUT = ROOT / "corpus"

UUID1 = "11111111-1111-1111-1111-111111111111"
UUID2 = "22222222-2222-2222-2222-222222222222"
UUID3 = "33333333-3333-3333-3333-333333333333"
UUID4 = "44444444-4444-4444-4444-444444444444"
UUID5 = "55555555-5555-5555-5555-555555555555"
UUID6 = "66666666-6666-6666-6666-666666666666"

KEY = base64.urlsafe_b64encode(bytes(range(32))).decode().rstrip("=")
PUB = KEY
SID = "71e35fbfba1cad7a"
ECH = "/g0ABAECAwQ="
PIN = "ab" * 32
PW = "task138-trojan-password"
HYAUTH = "task138-auth:task138-pass"
MARKER = "TASK138_RAW_DO_NOT_STORE"


def vless(*, uid=UUID1, host="vless.example", port=443, typ="tcp", sec="none",
          sni="", fp="", pbk="", sid="", spx="", flow="", path="", h="",
          svc="", auth="", multi="", alpn="", enc="none", encq="", mode="",
          extra="", kcp=None, name="vless", raw_query=None):
    params = []
    def add(k, v):
        if v not in ("", None):
            params.append(f"{k}={v}")
    add("type", typ)
    add("security", sec)
    add("sni", sni)
    add("fp", fp)
    add("pbk", pbk)
    add("sid", sid)
    add("spx", spx)
    add("flow", flow)
    add("path", path)
    add("host", h)
    add("servicename", svc)
    add("authority", auth)
    add("multimode", multi)
    add("alpn", alpn)
    add("encryption", encq if encq else ("" if enc == "none" else enc))
    add("mode", mode)
    add("extra", extra)
    if kcp:
        for k, v in kcp.items():
            add(k, v)
    query = raw_query if raw_query is not None else "&".join(params)
    return f"vless://{uid}@{host}:{port}?{query}#{name}"


def view(protocol, host, port, transport, security, name, **extra):
    out = {
        "protocol": protocol, "host": host, "port": port,
        "transport": transport, "security": security,
        "name": name, "has_credentials": True,
    }
    for key, value in extra.items():
        if value not in ("", 0, False, None):
            out[key] = value
    return out


def full(base, **secret):
    out = dict(base)
    out.update(secret)
    return out


def vmess(**kw):
    doc = {
        "v": "2", "ps": kw.get("ps", "vmess"), "add": kw.get("add", "vmess.example"),
        "port": kw.get("port", 443), "id": kw.get("id", UUID1),
        "aid": kw.get("aid", 0), "scy": kw.get("scy", "auto"),
        "net": kw.get("net", "ws"), "type": kw.get("type", "none"),
        "host": kw.get("host", ""), "path": kw.get("path", ""),
        "tls": kw.get("tls", "tls"), "sni": kw.get("sni", ""),
        "alpn": kw.get("alpn", ""), "fp": kw.get("fp", ""),
        "experiments": kw.get("experiments", ""),
    }
    doc.update(kw.get("extra", {}))
    raw = json.dumps(doc, separators=(",", ":"), ensure_ascii=True).encode()
    return "vmess://" + base64.b64encode(raw).decode()


def trojan(*, pw=PW, host="trojan.example", port=443, typ="tcp", sec="tls",
           sni="", fp="", path="", h="", svc="", auth="", multi="",
           alpn="", mode="", kcp=None, name="trojan"):
    params = []
    def add(k, v):
        if v not in ("", None):
            params.append(f"{k}={v}")
    add("type", typ)
    add("security", sec)
    add("sni", sni)
    add("fp", fp)
    add("path", path)
    add("host", h)
    add("servicename", svc)
    add("authority", auth)
    add("multimode", multi)
    add("alpn", alpn)
    add("mode", mode)
    if kcp:
        for k, v in kcp.items():
            add(k, v)
    return f"trojan://{pw}@{host}:{port}?{'&'.join(params)}#{name}"


def hy2(*, auth=HYAUTH, host="hy.example", port=443, sni="", insecure="",
        pin="", ech="", obfs="", obfspw="", name="hy2", scheme="hysteria2"):
    params = []
    def add(k, v):
        if v not in ("", None):
            params.append(f"{k}={v}")
    add("sni", sni)
    add("insecure", insecure)
    add("pinSHA256", pin)
    add("ech", ech)
    add("obfs", obfs)
    add("obfs-password", obfspw)
    return f"{scheme}://{auth}@{host}:{port}?{'&'.join(params)}#{name}"


valid_uri = [
    {
        "id": "U-VLESS-01", "protocol": "vless",
        "input": vless(host="reality-tcp.example", typ="tcp", sec="reality",
                       sni="cdn.example", fp="chrome", pbk=PUB, sid=SID, spx="/spx",
                       flow="xtls-rprx-vision", name="VLESS Reality TCP Vision"),
        "expect": [full(view("vless", "reality-tcp.example", 443, "tcp", "reality",
                            "VLESS Reality TCP Vision", sni="cdn.example", fingerprint="chrome",
                            spider_x="/spx", flow="xtls-rprx-vision"),
                       uuid=UUID1, public_key=PUB, short_id=SID, encryption="none")],
    },
    {
        "id": "U-VLESS-02", "protocol": "vless",
        "input": vless(host="reality-xhttp.example", typ="xhttp", sec="reality",
                       sni="cdn.example", fp="firefox", pbk=PUB, sid=SID, spx="/",
                       path="/rz", h="front.example", mode="stream-one",
                       name="VLESS Reality XHTTP"),
        "expect": [full(view("vless", "reality-xhttp.example", 443, "xhttp", "reality",
                            "VLESS Reality XHTTP", sni="cdn.example", fingerprint="firefox",
                            spider_x="/", path="/rz", host_header="front.example",
                            xhttp_mode="stream-one"),
                       uuid=UUID1, public_key=PUB, short_id=SID, encryption="none")],
    },
    {
        "id": "U-VLESS-03", "protocol": "vless",
        "input": vless(host="tls-xhttp.example", typ="xhttp", sec="tls", sni="tls.example",
                       fp="chrome", path="/tx", h="front.example", mode="auto",
                       alpn="h2,http/1.1", name="VLESS TLS XHTTP"),
        "expect": [full(view("vless", "tls-xhttp.example", 443, "xhttp", "tls",
                            "VLESS TLS XHTTP", sni="tls.example", fingerprint="chrome",
                            path="/tx", host_header="front.example", xhttp_mode="auto",
                            alpn="h2,http/1.1"),
                       uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-04", "protocol": "vless",
        "input": vless(host="grpc.example", typ="grpc", sec="tls", sni="grpc.example",
                       fp="chrome", svc="task138-svc", auth="grpc-auth.example",
                       multi="1", alpn="h2", name="VLESS gRPC TLS"),
        "expect": [full(view("vless", "grpc.example", 443, "grpc", "tls",
                            "VLESS gRPC TLS", sni="grpc.example", fingerprint="chrome",
                            service_name="task138-svc", grpc_authority="grpc-auth.example",
                            grpc_multi_mode=True, alpn="h2"),
                       uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-05", "protocol": "vless",
        "input": vless(host="ws.example", typ="ws", sec="tls", sni="ws.example",
                       fp="safari", path="/ws", h="ws-front.example", alpn="http/1.1",
                       name="VLESS WebSocket TLS"),
        "expect": [full(view("vless", "ws.example", 443, "ws", "tls",
                            "VLESS WebSocket TLS", sni="ws.example", fingerprint="safari",
                            path="/ws", host_header="ws-front.example", alpn="http/1.1"),
                       uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-06", "protocol": "vless",
        "input": vless(host="hu.example", typ="httpupgrade", sec="tls", sni="hu.example",
                       fp="chrome", path="/up", h="hu-front.example", name="VLESS HTTPUpgrade TLS"),
        "expect": [full(view("vless", "hu.example", 443, "httpupgrade", "tls",
                            "VLESS HTTPUpgrade TLS", sni="hu.example", fingerprint="chrome",
                            path="/up", host_header="hu-front.example"),
                       uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-07", "protocol": "vless",
        "input": vless(host="kcp.example", typ="kcp", sec="none",
                       kcp={"mtu": 1200, "tti": 50, "uplinkcapacity": 5,
                            "downlinkcapacity": 20, "cwndmultiplier": 2,
                            "maxsendingwindow": 1300}, name="VLESS mKCP"),
        "expect": [full(view("vless", "kcp.example", 443, "kcp", "none", "VLESS mKCP",
                            sni="kcp.example", kcp_mtu=1200, kcp_tti=50,
                            kcp_uplink_capacity=5, kcp_downlink_capacity=20,
                            kcp_cwnd_multiplier=2, kcp_max_sending_window=1300),
                       uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-08", "protocol": "vless",
        "input": vless(host="minimal.example", typ="tcp", sec="none", name="VLESS Minimal"),
        "expect": [full(view("vless", "minimal.example", 443, "tcp", "none", "VLESS Minimal",
                            sni="minimal.example"), uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-09", "protocol": "vless",
        "input": vless(host="port.example", port=1, typ="tcp", sec="none", name="VLESS Port 1"),
        "expect": [full(view("vless", "port.example", 1, "tcp", "none", "VLESS Port 1",
                            sni="port.example"), uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-10", "protocol": "vless",
        "input": vless(host="port.example", port=65535, typ="tcp", sec="none", name="VLESS Port Max"),
        "expect": [full(view("vless", "port.example", 65535, "tcp", "none", "VLESS Port Max",
                            sni="port.example"), uuid=UUID1, encryption="none")],
    },
    {
        "id": "U-VLESS-11", "protocol": "vless",
        "input": vless(host="mlkem.example", typ="tcp", sec="tls", sni="mlkem.example",
                       fp="chrome", alpn="h2", enc=f"mlkem768x25519plus.native.1rtt.{KEY}",
                       name="VLESS ML-KEM TLS"),
        "expect": [full(view("vless", "mlkem.example", 443, "tcp", "tls", "VLESS ML-KEM TLS",
                            sni="mlkem.example", fingerprint="chrome", alpn="h2"),
                       uuid=UUID1, encryption=f"mlkem768x25519plus.native.1rtt.{KEY}")],
    },
    {
        "id": "U-VMESS-01", "protocol": "vmess",
        "input": vmess(ps="VMess WebSocket TLS", net="ws", path="/vm", host="vm-front.example",
                       tls="tls", sni="vm.example", alpn="http/1.1", fp="chrome"),
        "expect": [full(view("vmess", "vmess.example", 443, "ws", "tls", "VMess WebSocket TLS",
                            sni="vm.example", path="/vm", host_header="vm-front.example",
                            alpn="http/1.1", fingerprint="chrome"), uuid=UUID1, encryption="auto")],
    },
    {
        "id": "U-VMESS-02", "protocol": "vmess",
        "input": vmess(ps="VMess gRPC TLS", net="grpc", path="task138-vmess-svc", tls="tls",
                       sni="grpc-vmess.example", alpn="h2"),
        "expect": [full(view("vmess", "vmess.example", 443, "grpc", "tls", "VMess gRPC TLS",
                            sni="grpc-vmess.example", service_name="task138-vmess-svc",
                            alpn="h2"), uuid=UUID1, encryption="auto")],
    },
    {
        "id": "U-VMESS-03", "protocol": "vmess",
        "input": vmess(ps="VMess TCP Cipher", net="tcp", port="", tls="tls",
                       scy="aes-128-gcm", sni="tcp-vmess.example"),
        "expect": [full(view("vmess", "vmess.example", 443, "tcp", "tls", "VMess TCP Cipher",
                            sni="tcp-vmess.example"), uuid=UUID1, encryption="aes-128-gcm")],
    },
    {
        "id": "U-VMESS-04", "protocol": "vmess",
        "input": vmess(ps="VMess WS None", net="ws", path="/n", host="none.example",
                       tls="", sni=""),
        "expect": [full(view("vmess", "vmess.example", 443, "ws", "none", "VMess WS None",
                            sni="vmess.example", path="/n", host_header="none.example"),
                       uuid=UUID1, encryption="auto")],
    },
    {
        "id": "U-TROJAN-01", "protocol": "trojan",
        "input": trojan(host="trojan-tls.example", sni="trojan.example", name="Trojan TLS"),
        "expect": [full(view("trojan", "trojan-tls.example", 443, "tcp", "tls", "Trojan TLS",
                            sni="trojan.example"), password=PW)],
    },
    {
        "id": "U-TROJAN-02", "protocol": "trojan",
        "input": trojan(host="trojan-ws.example", typ="ws", path="/tw", h="tw.example",
                       sni="trojan.example", alpn="http/1.1", name="Trojan WebSocket TLS"),
        "expect": [full(view("trojan", "trojan-ws.example", 443, "ws", "tls",
                            "Trojan WebSocket TLS", sni="trojan.example", path="/tw",
                            host_header="tw.example", alpn="http/1.1"), password=PW)],
    },
    {
        "id": "U-TROJAN-03", "protocol": "trojan",
        "input": trojan(host="trojan-grpc.example", typ="grpc", svc="task138-trojan-svc",
                       auth="tg.example", multi="1", sni="trojan.example", alpn="h2",
                       name="Trojan gRPC TLS"),
        "expect": [full(view("trojan", "trojan-grpc.example", 443, "grpc", "tls",
                            "Trojan gRPC TLS", sni="trojan.example",
                            service_name="task138-trojan-svc", grpc_authority="tg.example",
                            grpc_multi_mode=True, alpn="h2"), password=PW)],
    },
    {
        "id": "U-TROJAN-04", "protocol": "trojan",
        "input": trojan(host="trojan-xhttp.example", typ="xhttp", path="/tx", h="tx.example",
                       mode="stream-up", sni="trojan.example", name="Trojan XHTTP TLS"),
        "expect": [full(view("trojan", "trojan-xhttp.example", 443, "xhttp", "tls",
                            "Trojan XHTTP TLS", sni="trojan.example", path="/tx",
                            host_header="tx.example", xhttp_mode="stream-up"), password=PW)],
    },
    {
        "id": "U-TROJAN-05", "protocol": "trojan",
        "input": trojan(host="trojan-hu.example", typ="httpupgrade", path="/tu", h="tu.example",
                       sni="trojan.example", name="Trojan HTTPUpgrade TLS"),
        "expect": [full(view("trojan", "trojan-hu.example", 443, "httpupgrade", "tls",
                            "Trojan HTTPUpgrade TLS", sni="trojan.example", path="/tu",
                            host_header="tu.example"), password=PW)],
    },
    {
        "id": "U-TROJAN-06", "protocol": "trojan",
        "input": trojan(host="trojan-kcp.example", typ="kcp", sec="none",
                       kcp={"mtu": 576, "tti": 10, "uplinkcapacity": 1,
                            "downlinkcapacity": 1, "cwndmultiplier": 1,
                            "maxsendingwindow": 576}, name="Trojan mKCP"),
        "expect": [full(view("trojan", "trojan-kcp.example", 443, "kcp", "none", "Trojan mKCP",
                            sni="trojan-kcp.example", kcp_mtu=576, kcp_tti=10,
                            kcp_uplink_capacity=1, kcp_downlink_capacity=1,
                            kcp_cwnd_multiplier=1, kcp_max_sending_window=576), password=PW)],
    },
    {
        "id": "U-HY2-01", "protocol": "hysteria2",
        "input": hy2(host="hy-min.example", name="Hysteria2 Minimal"),
        "expect": [full(view("hysteria", "hy-min.example", 443, "hysteria", "tls",
                            "Hysteria2 Minimal", sni="hy-min.example"), hysteria_auth=HYAUTH,
                       alpn="h3")],
    },
    {
        "id": "U-HY2-02", "protocol": "hy2",
        "input": hy2(host="hy-full.example", port=8443, sni="hy.example", pin=PIN, ech=ECH,
                     scheme="hy2", name="Hysteria2 Full"),
        "expect": [full(view("hysteria", "hy-full.example", 8443, "hysteria", "tls",
                            "Hysteria2 Full", sni="hy.example"), hysteria_auth=HYAUTH,
                       alpn="h3", ech_config_list=ECH, pinned_peer_cert_sha256=PIN)],
    },
    {
        "id": "U-HY2-03", "protocol": "hysteria2",
        "input": hy2(host="hy-insecure0.example", insecure="0", name="Hysteria2 Insecure 0"),
        "expect": [full(view("hysteria", "hy-insecure0.example", 443, "hysteria", "tls",
                            "Hysteria2 Insecure 0", sni="hy-insecure0.example"),
                       hysteria_auth=HYAUTH, alpn="h3")],
    },
]

invalid_uri = [
    {"id": "N-URI-01", "input": "vless://not-a-uuid@x.example:443?type=tcp#bad", "reason": "id is not a UUID"},
    {"id": "N-URI-02", "input": vless(host="x.example", port=0), "reason": "port is out of range"},
    {"id": "N-URI-03", "input": vless(host="x.example", port=65536), "reason": "port is out of range"},
    {"id": "N-URI-04", "input": "vless://" + UUID1 + "@x.example:443?type=tcp&type=ws#dup", "reason": "duplicate parameter"},
    {"id": "N-URI-05", "input": vless(host="x.example", raw_query="type=tcp&x_padding_bytes=1"), "reason": "unsupported parameter"},
    {"id": "N-URI-06", "input": vless(host="x.example", typ="tcp", sec="reality", sni="x.example"), "reason": "reality requires a public key"},
    {"id": "N-URI-07", "input": vless(host="x.example", typ="ws", sec="tls", path="/x", flow="xtls-rprx-vision"), "reason": "flow requires tcp"},
    {"id": "N-URI-08", "input": vless(host="x.example", typ="tcp", sec="reality", pbk=PUB, alpn="h2"), "reason": "alpn is not supported with reality"},
    {"id": "N-URI-09", "input": vless(host="x.example", typ="tcp", sec="tls", spx="/x"), "reason": "spx is only valid for reality"},
    {"id": "N-URI-10", "input": vless(host="x.example", typ="grpc", sec="tls"), "reason": "grpc requires serviceName"},
    {"id": "N-URI-11", "input": vless(host="x.example", typ="ws", sec="tls", path="/x", mode="auto"), "reason": "mode is only valid for xhttp"},
    {"id": "N-URI-12", "input": vless(host="x.example", typ="xhttp", sec="tls", path="/x", extra="abc"), "reason": "xhttp extra is not supported"},
    {"id": "N-URI-13", "input": vless(host="x.example", typ="kcp", kcp={"mtu": 500}), "reason": "kcp mtu is out of range"},
    {"id": "N-URI-14", "input": vless(host="x.example", raw_query="type=%zz"), "reason": "malformed"},
    {"id": "N-URI-15", "input": vless(host="x.example", typ="h2", sec="tls"), "reason": "unsupported transport: h2"},
    {"id": "N-URI-16", "input": vless(host="x.example", typ="ws", sec="reality", pbk=PUB), "reason": "reality supports only tcp or xhttp"},
    {"id": "N-URI-17", "input": vmess(ps="bad aid", aid=1), "reason": "alterId must be 0"},
    {"id": "N-URI-18", "input": vmess(ps="bad cipher", scy="none"), "reason": "scy=none is not a working cipher"},
    {"id": "N-URI-19", "input": vmess(ps="unknown", extra={"unknown": "x"}), "reason": "unknown field"},
    {"id": "N-URI-20", "input": vmess(ps="experiments", experiments="x"), "reason": "experiments are not supported"},
    {"id": "N-URI-21", "input": vmess(ps="reality", tls="reality"), "reason": "reality is not supported"},
    {"id": "N-URI-22", "input": vmess(ps="bad port", port=70000), "reason": "port is out of range"},
    {"id": "N-URI-23", "input": vmess(ps="grpc no path", net="grpc", path=""), "reason": "grpc requires a service name"},
    {"id": "N-URI-24", "input": "vmess://%%%", "reason": "payload is not base64"},
    {"id": "N-URI-25", "input": "trojan://@trojan.example:443?type=tcp#missing", "reason": "missing password"},
    {"id": "N-URI-26", "input": trojan(host="t.example", typ="ws", sec="none", path="/x"), "reason": "tls is required for ws or grpc"},
    {"id": "N-URI-27", "input": trojan(host="t.example", sec="reality"), "reason": "reality is not supported"},
    {"id": "N-URI-28", "input": trojan(host="t.example", typ="tcp", svc="x"), "reason": "gRPC parameters require type=grpc"},
    {"id": "N-URI-29", "input": trojan(host="t.example", typ="ws", path="/x", mode="auto"), "reason": "mode is only valid for xhttp"},
    {"id": "N-URI-30", "input": trojan(host="t.example", sec="tls").replace("#trojan", "&insecure=1#trojan"), "reason": "unsupported parameter"},
    {"id": "N-URI-31", "input": hy2(host="h.example", insecure="1"), "reason": "insecure=1 is not allowed"},
    {"id": "N-URI-32", "input": hy2(host="h.example", obfs="salamander"), "reason": "obfs is not supported"},
    {"id": "N-URI-33", "input": hy2(host="h.example", pin="abc"), "reason": "pinSHA256"},
    {"id": "N-URI-34", "input": hy2(host="h.example", ech="not-base64!"), "reason": "ech is not valid base64"},
    {"id": "N-URI-35", "input": "hysteria2://auth@a.example,b.example:443#multi", "reason": "multi-port authorities are not supported"},
    {"id": "N-URI-36", "input": "hysteria2://@h.example:443#missing", "reason": "missing authentication"},
    {"id": "N-URI-37", "input": hy2(host="h.example", port=70000), "reason": "port is out of range"},
]


def tls(server="tls.example", alpn=None, ech="", pin="", fp="chrome"):
    out = {"serverName": server, "fingerprint": fp}
    if alpn:
        out["alpn"] = alpn
    if ech:
        out["echConfigList"] = ech
    if pin:
        out["pinnedPeerCertSha256"] = pin
    return out


def reality(server="cdn.example", fp="chrome", pbk=PUB, sid=SID, spx="/"):
    return {"serverName": server, "fingerprint": fp, "publicKey": pbk,
            "shortId": sid, "spiderX": spx}


def vless_out(*, tag="vless", host="vless.example", port=443, network="tcp",
              security="none", tls_settings=None, reality_settings=None,
              transport=None, uid=UUID1, encryption="none", flow="", settings=None):
    stream = {"network": network, "security": security}
    if tls_settings is not None:
        stream["tlsSettings"] = tls_settings
    if reality_settings is not None:
        stream["realitySettings"] = reality_settings
    if transport:
        stream.update(transport)
    user = {"id": uid, "encryption": encryption}
    if flow:
        user["flow"] = flow
    return {
        "tag": tag, "protocol": "vless",
        "settings": settings or {"vnext": [{"address": host, "port": port, "users": [user]}]},
        "streamSettings": stream,
    }


def vmess_out(*, tag="vmess", host="vmess.example", port=443, network="ws",
              security="tls", tls_settings=None, transport=None, uid=UUID1,
              alter=0, cipher="auto", settings=None):
    stream = {"network": network, "security": security}
    if tls_settings is not None:
        stream["tlsSettings"] = tls_settings
    if transport:
        stream.update(transport)
    return {
        "tag": tag, "protocol": "vmess",
        "settings": settings or {"vnext": [{"address": host, "port": port,
                                             "users": [{"id": uid, "alterId": alter,
                                                        "security": cipher}]}]},
        "streamSettings": stream,
    }


def trojan_out(*, tag="trojan", servers=None, network="tcp", security="tls",
               tls_settings=None, transport=None):
    stream = {"network": network, "security": security}
    if tls_settings is not None:
        stream["tlsSettings"] = tls_settings
    if transport:
        stream.update(transport)
    return {
        "tag": tag, "protocol": "trojan",
        "settings": {"servers": servers or [{"address": "trojan.example", "port": 443,
                                             "password": PW}]},
        "streamSettings": stream,
    }


def hy2_out(*, tag="hy2", host="hy.example", port=443, auth=HYAUTH,
            tls_settings=None, idle=0):
    hs = {"version": 2, "auth": auth}
    if idle:
        hs["udpIdleTimeout"] = idle
    return {
        "tag": tag, "protocol": "hysteria",
        "settings": {"version": 2, "address": host, "port": port},
        "streamSettings": {"network": "hysteria", "security": "tls",
                           "tlsSettings": tls_settings or tls(server=host, alpn=["h3"]),
                           "hysteriaSettings": hs},
    }


valid_json = [
    {
        "id": "J-VLESS-01", "protocol": "vless",
        "doc": vless_out(tag="J-VLESS-01", host="json-reality.example", network="tcp",
                         security="reality", reality_settings=reality(),
                         flow="xtls-rprx-vision"),
        "expect": [full(view("vless", "json-reality.example", 443, "tcp", "reality",
                            "J-VLESS-01", sni="cdn.example", fingerprint="chrome",
                            spider_x="/", flow="xtls-rprx-vision"),
                       uuid=UUID1, public_key=PUB, short_id=SID, encryption="none")],
    },
    {
        "id": "J-VLESS-02", "protocol": "vless",
        "doc": vless_out(tag="J-VLESS-02", host="json-xhttp.example", network="xhttp",
                         security="tls", tls_settings=tls(server="xhttp-tls.example",
                                                          alpn=["h2", "http/1.1"], ech=ECH, pin=PIN),
                         transport={"xhttpSettings": {"path": "/jx", "host": "jx.example",
                                                      "mode": "packet-up"}}),
        "expect": [full(view("vless", "json-xhttp.example", 443, "xhttp", "tls",
                            "J-VLESS-02", sni="xhttp-tls.example", fingerprint="chrome",
                            path="/jx", host_header="jx.example", xhttp_mode="packet-up",
                            alpn="h2,http/1.1"), uuid=UUID1, encryption="none",
                       ech_config_list=ECH, pinned_peer_cert_sha256=PIN)],
    },
    {
        "id": "J-VLESS-03", "protocol": "vless",
        "doc": [
            vless_out(tag="J-GRPC", host="json-grpc.example", network="grpc",
                      security="tls", tls_settings=tls(server="grpc-tls.example", alpn=["h2"]),
                      transport={"grpcSettings": {"serviceName": "task138-json-svc",
                                                  "authority": "json-auth.example",
                                                  "multiMode": True}}),
            vless_out(tag="J-HU", host="json-hu.example", network="httpupgrade",
                      security="tls", tls_settings=tls(server="hu-tls.example"),
                      transport={"httpupgradeSettings": {"path": "/jhu", "host": "jhu.example"}}),
        ],
        "expect": [
            full(view("vless", "json-grpc.example", 443, "grpc", "tls", "J-GRPC",
                      sni="grpc-tls.example", fingerprint="chrome", service_name="task138-json-svc",
                      grpc_authority="json-auth.example", grpc_multi_mode=True, alpn="h2"),
                 uuid=UUID1, encryption="none"),
            full(view("vless", "json-hu.example", 443, "httpupgrade", "tls", "J-HU",
                      sni="hu-tls.example", fingerprint="chrome", path="/jhu",
                      host_header="jhu.example"), uuid=UUID1, encryption="none"),
        ],
    },
    {
        "id": "J-VMESS-01", "protocol": "vmess",
        "doc": vmess_out(tag="J-VMESS-01", host="json-vmess.example", network="ws",
                         security="tls", tls_settings=tls(server="vmess-tls.example",
                                                          alpn=["http/1.1"]),
                         transport={"wsSettings": {"path": "/jv", "headers": {"Host": "jv.example"}}},
                         cipher="chacha20-poly1305"),
        "expect": [full(view("vmess", "json-vmess.example", 443, "ws", "tls",
                            "J-VMESS-01", sni="vmess-tls.example", fingerprint="chrome",
                            path="/jv", host_header="jv.example", alpn="http/1.1"),
                       uuid=UUID1, encryption="chacha20-poly1305")],
    },
    {
        "id": "J-TROJAN-01", "protocol": "trojan",
        "doc": trojan_out(tag="J-TROJAN-01", servers=[
            {"address": "j-trojan-1.example", "port": 443, "password": PW},
            {"address": "j-trojan-2.example", "port": 8443, "password": PW},
        ], tls_settings=tls(server="trojan-tls.example", alpn=["h2"])),
        "expect": [
            full(view("trojan", "j-trojan-1.example", 443, "tcp", "tls", "J-TROJAN-01 #1",
                      sni="trojan-tls.example", fingerprint="chrome", alpn="h2"), password=PW),
            full(view("trojan", "j-trojan-2.example", 8443, "tcp", "tls", "J-TROJAN-01 #2",
                      sni="trojan-tls.example", fingerprint="chrome", alpn="h2"), password=PW),
        ],
    },
    {
        "id": "J-HY2-01", "protocol": "hysteria",
        "doc": hy2_out(tag="J-HY2-01", host="json-hy.example", tls_settings=tls(
            server="json-hy.example", alpn=["h3"], ech=ECH, pin=PIN)),
        "expect": [full(view("hysteria", "json-hy.example", 443, "hysteria", "tls",
                            "J-HY2-01", sni="json-hy.example"), hysteria_auth=HYAUTH,
                       alpn="h3", ech_config_list=ECH, pinned_peer_cert_sha256=PIN)],
    },
    {
        "id": "J-MULTI-01", "protocol": "multi",
        "doc": {
            "log": {"loglevel": "warning"},
            "dns": {"servers": ["1.1.1.1"]},
            "inbounds": [{"port": 1080, "protocol": "socks"}],
            "routing": {"rules": []},
            "task138_marker": MARKER,
            "outbounds": [
                vless_out(tag="J-M-VLESS", host="multi-vless.example", network="xhttp",
                          security="tls", tls_settings=tls(server="mv.example"),
                          transport={"xhttpSettings": {"path": "/mv", "host": "mv.example",
                                                       "mode": "stream-one"}}),
                vmess_out(tag="J-M-VMESS", host="multi-vmess.example", network="ws",
                          security="tls", tls_settings=tls(server="mm.example"),
                          transport={"wsSettings": {"path": "/mm",
                                                    "headers": {"Host": "mm.example"}}}),
                trojan_out(tag="J-M-TROJAN", servers=[{"address": "multi-trojan.example",
                                                       "port": 443, "password": PW}],
                           tls_settings=tls(server="mt.example")),
                hy2_out(tag="J-M-HY2", host="multi-hy.example"),
                {"tag": "direct", "protocol": "freedom"},
                {"tag": "blackhole", "protocol": "blackhole"},
            ],
        },
        "ignored_sections": ["dns", "inbounds", "log", "routing", "task138_marker"],
        "expect": [
            full(view("vless", "multi-vless.example", 443, "xhttp", "tls", "J-M-VLESS",
                      sni="mv.example", fingerprint="chrome", path="/mv",
                      host_header="mv.example", xhttp_mode="stream-one"),
                 uuid=UUID1, encryption="none"),
            full(view("vmess", "multi-vmess.example", 443, "ws", "tls", "J-M-VMESS",
                      sni="mm.example", fingerprint="chrome", path="/mm",
                      host_header="mm.example"), uuid=UUID1, encryption="auto"),
            full(view("trojan", "multi-trojan.example", 443, "tcp", "tls", "J-M-TROJAN",
                      sni="mt.example", fingerprint="chrome"), password=PW),
            full(view("hysteria", "multi-hy.example", 443, "hysteria", "tls", "J-M-HY2",
                      sni="multi-hy.example"), hysteria_auth=HYAUTH, alpn="h3"),
        ],
    },
    {
        "id": "J-VLESS-04", "protocol": "vless",
        "doc": vless_out(tag="J-MULTIUSER", host="multi-user.example", settings={
            "vnext": [{"address": "multi-user.example", "port": 443, "users": [
                {"id": UUID1, "encryption": "none"},
                {"id": UUID2, "encryption": "none", "flow": ""},
            ]}]}, network="tcp", security="tls", tls_settings=tls(server="mu.example")),
        "expect": [
            full(view("vless", "multi-user.example", 443, "tcp", "tls", "J-MULTIUSER #1",
                      sni="mu.example", fingerprint="chrome"), uuid=UUID1, encryption="none"),
            full(view("vless", "multi-user.example", 443, "tcp", "tls", "J-MULTIUSER #2",
                      sni="mu.example", fingerprint="chrome"), uuid=UUID2, encryption="none"),
        ],
    },
    {
        "id": "J-VMESS-02", "protocol": "vmess",
        "doc": vmess_out(tag="J-VMESS-MULTI", network="tcp", security="tls",
                         tls_settings=tls(server="vm.example"), settings={
                             "vnext": [{"address": "vmess.example", "port": 443, "users": [
                                 {"id": UUID1, "alterId": 0, "security": "auto"},
                                 {"id": UUID2, "alterId": 0, "security": "aes-128-gcm"},
                             ]}]}),
        "expect": [
            full(view("vmess", "vmess.example", 443, "tcp", "tls", "J-VMESS-MULTI #1",
                      sni="vm.example", fingerprint="chrome"), uuid=UUID1, encryption="auto"),
            full(view("vmess", "vmess.example", 443, "tcp", "tls", "J-VMESS-MULTI #2",
                      sni="vm.example", fingerprint="chrome"), uuid=UUID2, encryption="aes-128-gcm"),
        ],
    },
    {
        "id": "J-MIXED", "protocol": "mixed",
        "doc": [
            {"tag": "direct", "protocol": "freedom"},
            vless_out(tag="J-MIXED-VLESS", host="mixed.example", network="tcp",
                      security="tls", tls_settings=tls(server="mixed.example")),
            {"tag": "foreign", "protocol": "shadowsocks", "settings": {"servers": []}},
        ],
        "allow_rejected": 1,
        "expect": [full(view("vless", "mixed.example", 443, "tcp", "tls", "J-MIXED-VLESS",
                            sni="mixed.example", fingerprint="chrome"), uuid=UUID1,
                       encryption="none")],
    },
]

invalid_json = [
    {"id": "N-JSON-01", "raw": '{"protocol":"vless","protocol":"vmess"}',
     "error_contains": "duplicate JSON object key"},
    {"id": "N-JSON-02", "raw_hex": "7b2270726f746f636f6c223a22766c657373222c2273657474696e6773223a7dff",
     "error_contains": "not valid UTF-8"},
    {"id": "N-JSON-03", "raw": '{"protocol":"vless","settings":{}} trailing',
     "error_contains": "trailing JSON data"},
    {"id": "N-JSON-04", "deep": True, "error_contains": "nesting is too deep"},
    {"id": "N-JSON-05", "oversize": True, "error_contains": "input is too large"},
    {"id": "N-JSON-06", "raw": '{"outbounds":{}}', "error_contains": "outbounds must be an array"},
    {"id": "N-JSON-07", "doc": {"outbounds": [
        {"tag": "bad", "protocol": "shadowsocks", "settings": {}},
        vless_out(tag="good", host="good.example", network="tcp", security="tls",
                  tls_settings=tls(server="good.example")),
    ]}, "allow_rejected": 1, "expect": [view("vless", "good.example", 443, "tcp", "tls",
                                            "good", sni="good.example", fingerprint="chrome")]},
    {"id": "N-JSON-08", "doc": {"outbounds": [vless_out(
        tag="conflict", host="x.example", network="xhttp", security="tls",
        tls_settings=tls(), transport={"xhttpSettings": {"path": "/x"},
                                       "splithttpSettings": {"path": "/y"}})],
    }, "error_contains": "cannot be combined"},
    {"id": "N-JSON-09", "doc": {"outbounds": [vless_out(
        tag="tlsmis", host="x.example", network="tcp", security="none",
        tls_settings=tls())]}, "error_contains": "tlsSettings requires security=tls"},
    {"id": "N-JSON-10", "doc": {"outbounds": [vless_out(
        tag="realmis", host="x.example", network="tcp", security="tls",
        reality_settings=reality())]}, "error_contains": "realitySettings requires security=reality"},
    {"id": "N-JSON-11", "doc": {"outbounds": [vless_out(
        tag="mux", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_outbound": {"mux": {"enabled": True}},
     "error_contains": "mux is not supported"},
    {"id": "N-JSON-12", "doc": {"outbounds": [vless_out(
        tag="sockopt", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_stream": {"sockopt": {"mark": 1}},
     "error_contains": "sockopt or tcpSettings is not supported"},
    {"id": "N-JSON-13", "doc": {"outbounds": [vless_out(
        tag="send", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_outbound": {"sendThrough": "0.0.0.0"},
     "error_contains": "sendThrough is not supported"},
    {"id": "N-JSON-14", "doc": {"outbounds": [vless_out(
        tag="proxy", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_outbound": {"proxySettings": {"tag": "x"}},
     "error_contains": "proxySettings"},
    {"id": "N-JSON-15", "doc": {"outbounds": [vless_out(
        tag="target", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_outbound": {"targetStrategy": "x"},
     "error_contains": "targetStrategy is not supported"},
    {"id": "N-JSON-16", "doc": {"outbounds": [vless_out(
        tag="unknown", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_outbound": {"unknown": True},
     "error_contains": "unknown field or invalid type"},
    {"id": "N-JSON-17", "doc": {"outbounds": [vmess_out(
        tag="aid", alter=1)]}, "error_contains": "alterId must be 0"},
    {"id": "N-JSON-18", "doc": {
        "outbounds": [{
            "tag": "hy1", "protocol": "hysteria",
            "settings": {"version": 1, "address": "h.example", "port": 443},
            "streamSettings": {
                "network": "hysteria", "security": "tls",
                "hysteriaSettings": {"version": 2, "auth": "a"},
            },
        }],
    }, "error_contains": "version must be 2"},
    {"id": "N-JSON-19", "doc": {"outbounds": [vless_out(
        tag="port", host="x.example", port=0, network="tcp", security="tls",
        tls_settings=tls())]}, "error_contains": "port is out of range"},
    {"id": "N-JSON-20", "doc": {"outbounds": [vless_out(
        tag="streamfield", host="x.example", network="tcp", security="tls",
        tls_settings=tls())]}, "extra_stream": {"unknownStream": True},
     "error_contains": "unknown field or invalid type"},
    {"id": "N-JSON-21", "doc": {"outbounds": [hy2_out(
        tag="hyidle", host="h.example", idle=30)]}, "error_contains": "udpIdleTimeout is not supported"},
    {"id": "N-JSON-22", "doc": {"outbounds": [vless_out(
        tag="allow", host="x.example", network="tcp", security="tls",
        tls_settings={"serverName": "x.example", "allowInsecure": True})]},
     "error_contains": "allowInsecure is not allowed"},
]


def apply_extra(fixture):
    doc = fixture.get("doc")
    if doc is None:
        return
    if isinstance(doc, dict) and "outbounds" in doc:
        outbounds = doc["outbounds"]
    elif isinstance(doc, list):
        outbounds = doc
    else:
        outbounds = [doc]
    target = None
    for out in outbounds:
        if isinstance(out, dict) and out.get("tag", "").startswith(
                ("mux", "sockopt", "send", "proxy", "target", "unknown", "streamfield")):
            target = out
            break
    if target is None:
        return
    target.update(fixture.get("extra_outbound", {}))
    stream = target.setdefault("streamSettings", {})
    stream.update(fixture.get("extra_stream", {}))


for fixture in valid_json + invalid_json:
    apply_extra(fixture)


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    corpus = {
        "version": 1,
        "note": "Generated non-production fixtures. Run generate_corpus.py to reproduce.",
        "valid_uri": valid_uri,
        "invalid_uri": invalid_uri,
        "valid_json": valid_json,
        "invalid_json": invalid_json,
        "url_json_fixture": "J-HY2-01",
    }
    body = json.dumps(corpus, indent=2, sort_keys=False) + "\n"
    (OUT / "fixtures.json").write_text(body, encoding="utf-8")
    print(f"wrote {OUT / 'fixtures.json'}")
    print(f"valid_uri={len(valid_uri)} invalid_uri={len(invalid_uri)} "
          f"valid_json={len(valid_json)} invalid_json={len(invalid_json)}")


if __name__ == "__main__":
    main()
