#!/usr/bin/env python3
"""Bounded traffic fixture for the isolated two-node NPMX laboratory."""
import http.server
import ssl
import sys
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor

if sys.argv[1] == "upstream":
    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(200)
            self.send_header("Content-Type", "text/plain")
            self.end_headers()
            try:
                if self.path == "/stream":
                    for _ in range(7200):
                        self.wfile.write(b"stream-alive\n")
                        self.wfile.flush()
                        time.sleep(0.2)
                else:
                    self.wfile.write(b"npmi-upstream-ok")
            except (BrokenPipeError, ConnectionResetError):
                pass
        def log_message(self, *args):
            pass
    http.server.ThreadingHTTPServer(("127.0.0.1", 19090), Handler).serve_forever()

duration = int(sys.argv[2])
deadline = time.monotonic() + duration
# Self-signed certificate belongs solely to the fixture.
context = ssl.create_default_context(cafile="/opt/qualification/test.crt")
def poll(url, host, expected):
    count = 0
    while time.monotonic() < deadline:
        request = urllib.request.Request(url, headers={"Host": host})
        with urllib.request.urlopen(request, timeout=10, context=context) as response:
            data = response.read()
            assert response.status == 200 and expected in data, (url, response.status)
        count += 1
        time.sleep(0.5)
    return count

def stream():
    received = 0
    connections = 0
    while time.monotonic() < deadline:
        request = urllib.request.Request("http://127.0.0.1/stream", headers={"Host":"traffic.qualification.test"})
        with urllib.request.urlopen(request, timeout=15) as response:
            assert response.status == 200
            connections += 1
            while time.monotonic() < deadline:
                line = response.readline()
                if not line:
                    break
                assert line == b"stream-alive\n"
                received += 1
    assert received > duration, received
    return {"stream_lines": received, "stream_connections": connections}

# The fixture certificate includes IP SAN 127.0.0.1 for verification.
with ThreadPoolExecutor(max_workers=4) as pool:
    jobs = [
        pool.submit(poll, "http://127.0.0.1/", "unconfigured.qualification.test", b"Host not configured"),
        pool.submit(poll, "http://127.0.0.1/health", "traffic.qualification.test", b"npmi-upstream-ok"),
        pool.submit(poll, "https://traffic.qualification.test/health", "traffic.qualification.test", b"npmi-upstream-ok"),
        pool.submit(stream),
    ]
    print("PASS: continuous default HTTP, proxied HTTP, verified HTTPS, and stream traffic", [j.result() for j in jobs])
