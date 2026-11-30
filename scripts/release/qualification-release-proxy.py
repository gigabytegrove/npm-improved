#!/usr/bin/env python3
"""Test-only HTTPS CONNECT proxy. Serve exact unpublished release artifacts.

The application and Go updater use their normal HTTPS clients and certificate
verification, with a fixture CA trusted only by the disposable qualification
containers. No traffic leaves the isolated Docker-in-Docker network.
"""
import hashlib
import http.server
import json
from pathlib import Path
import shutil
import socketserver
import ssl
import sys
from urllib.parse import urlsplit

root = Path(sys.argv[1])
revision = sys.argv[2]
tags = ("v1.8.5", "v1.8.5-rc.1")
releases = {}
for tag in tags:
    names = [f"npm-improved-{tag}-linux-amd64.tar.gz", f"npm-improved-{tag}-SHA256SUMS.txt"]
    assets = []
    for name in names:
        file = root / name
        with file.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        assets.append({"name": name, "size": file.stat().st_size, "digest": "sha256:" + digest})
    releases[tag] = dict(tag_name=tag, name=tag, target_commitish=revision,
                         draft=False, prerelease="-" in tag, assets=assets)

class ReleaseHTTP(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.0"
    def do_GET(self):
        path = urlsplit(self.path).path
        api = "/repos/gigabytegrove/npm-improved/releases"
        if path == api + "/latest":
            return self.json(releases[tags[0]])
        if path == api:
            return self.json(list(releases.values()))
        if path.startswith(api + "/tags/"):
            value = releases.get(path.rsplit("/", 1)[1])
            if value is not None:
                return self.json(value)
        prefix = "/gigabytegrove/npm-improved/releases/download/"
        if path.startswith(prefix):
            bits = path[len(prefix):].split("/")
            if len(bits) == 2 and bits[0] in releases and any(a["name"] == bits[1] for a in releases[bits[0]]["assets"]):
                file = root / bits[1]
                self.send_response(200)
                self.send_header("Content-Length", str(file.stat().st_size))
                self.send_header("Content-Type", "application/octet-stream")
                self.end_headers()
                with file.open("rb") as stream:
                    shutil.copyfileobj(stream, self.wfile, 1024 * 1024)
                return
        self.send_error(404)
    def json(self, value):
        data = json.dumps(value).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain(root / "fixture.pem", root / "fixture.key")

class Connect(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(180)
        first = self.rfile.readline(4096).decode("ascii", "replace").strip().split()
        if len(first) != 3 or first[0] != "CONNECT" or first[1] not in ("api.github.com:443", "github.com:443"):
            self.wfile.write(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
            return
        for _ in range(100):
            line = self.rfile.readline(8192)
            if not line or line == b"\r\n":
                break
        else:
            return
        self.wfile.write(b"HTTP/1.1 200 Connection Established\r\n\r\n")
        self.wfile.flush()
        with context.wrap_socket(self.connection, server_side=True) as tls:
            ReleaseHTTP(tls, self.client_address, self.server)

class Server(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True

with Server(("127.0.0.1", 18443), Connect) as server:
    server.serve_forever()
