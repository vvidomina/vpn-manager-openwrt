#!/usr/bin/env python3
"""Minimal loopback TLS server used as the REALITY destination in host tests.

REALITY expects its destination to speak TLS; this server exists only so the
test does not depend on any external site. It is bound to 127.0.0.1 and serves a
fixed HTTP response.

Usage: tls-masquerade.py <port> <cert.pem> <key.pem>
"""

import http.server
import ssl
import sys


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_GET(self):
        body = b"task78-masquerade\n"
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        sys.stderr.write("masquerade: " + (fmt % args) + "\n")


def main():
    port = int(sys.argv[1])
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(sys.argv[2], sys.argv[3])
    ctx.set_alpn_protocols(["h2", "http/1.1"])
    srv = http.server.HTTPServer(("127.0.0.1", port), Handler)
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    srv.serve_forever()


if __name__ == "__main__":
    main()
