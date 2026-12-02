"""Live protocol fixtures for the executable's category-specific API tests."""
import contextlib
import http.client
import http.server
import json
import os
import pathlib
import shlex
import socket
import socketserver
import subprocess
import threading


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def stream_module(nginx):
    version = subprocess.run([nginx, "-V"], capture_output=True, text=True, check=True).stderr
    args = shlex.split(version.partition("configure arguments:")[2])
    if "--with-stream=dynamic" in args:
        override = os.environ.get("NPMI_STREAM_MODULE", "")
        directory = next((x.split("=", 1)[1] for x in args if x.startswith("--modules-path=")), "")
        candidate = pathlib.Path(override or str(pathlib.Path(directory) / "ngx_stream_module.so"))
        require(candidate.is_absolute() and candidate.is_file(), "Installed NGINX stream module is required")
        return str(candidate)
    require("--with-stream" in args, "NGINX lacks stream support")
    return ""


class HTTPBackend(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        body = ("npmi-proxy-fixture:" + self.headers.get("X-Application-Key", "")).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class TCPEcho(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(3)
        data = self.request.recv(4096)
        self.request.sendall(data)


class UDPEcho(socketserver.BaseRequestHandler):
    def handle(self):
        data, sock = self.request
        sock.sendto(data, self.client_address)


@contextlib.contextmanager
def running(server):
    server.daemon_threads = True
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield server
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)
        require(not thread.is_alive(), "Protocol fixture did not stop")


def http_traffic(port, host, headers=None):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=3)
    try:
        conn.request("GET", "/", headers={"Host": host, **(headers or {})})
        response = conn.getresponse()
        return response.status, response.read()
    finally:
        conn.close()


def tcp_echo(port, message):
    with socket.create_connection(("127.0.0.1", port), timeout=3) as conn:
        conn.sendall(message)
        received = bytearray()
        while len(received) < len(message):
            chunk = conn.recv(len(message) - len(received))
            if not chunk:
                break
            received.extend(chunk)
        return bytes(received)


def udp_echo(port, message):
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as conn:
        conn.settimeout(3)
        conn.sendto(message, ("127.0.0.1", port))
        reply, _ = conn.recvfrom(4096)
        return reply


def unused_dual_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as tcp, socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
        tcp.bind(("127.0.0.1", 0))
        port = tcp.getsockname()[1]
        udp.bind(("127.0.0.1", port))
        return port


@contextlib.contextmanager
def fixtures():
    with running(http.server.ThreadingHTTPServer(("127.0.0.1", 0), HTTPBackend)) as web:
        with running(socketserver.ThreadingTCPServer(("127.0.0.1", 0), TCPEcho)) as tcp:
            with running(socketserver.ThreadingUDPServer(("127.0.0.1", tcp.server_address[1]), UDPEcho)) as udp:
                yield web.server_address[1], tcp.server_address[1]


def exercise_services(admin, wait_for, traffic_port, revision):
    events = []
    proxy_path, dead_path, stream_path = "/api/v2/proxy-hosts", "/api/v2/404-hosts", "/api/v2/streams"

    def mutate(method, path, item, action, resource=None):
        nonlocal revision
        body = {"revision": revision}
        if method == "DELETE":
            body["confirm_id"] = resource
        else:
            body["item"] = item
        code, data = admin(method, path, body)
        require(code == (201 if method == "POST" else 200), f"{action} failed: HTTP {code}")
        revision += 1
        require(data["revision"] == revision and (resource is None or data["id"] == resource), "Incorrect resource/revision")
        events.append((action, revision, "committed"))
        return data["id"]

    with fixtures() as (web_port, echo_port):
        proxy = {"names": ["proxy.test"], "pool": {"Backends": [{"Address": "127.0.0.1", "Port": web_port}]},
                 "upstream": {"RequestHeaders": [{"Name": "X-Application-Key", "Value": "fixture-key"}]}}
        proxy_id = mutate("POST", proxy_path, proxy, "proxy.create")
        wait_for(lambda: http_traffic(traffic_port, "proxy.test") == (200, b"npmi-proxy-fixture:fixture-key"), "actual HTTP proxy traffic")
        status, data = admin("GET", proxy_path)
        require(status == 200 and "fixture-key" not in json.dumps(data) and "X-Application-Key" in json.dumps(data), "Write-only header leaked or disappeared")
        dead_id = mutate("POST", dead_path, {"names": ["missing.test"]}, "dead_host.create")
        wait_for(lambda: http_traffic(traffic_port, "missing.test")[0] == 404, "explicit 404 host traffic")
        stream_port = unused_dual_port()
        stream = {"bind": "127.0.0.1", "port": stream_port, "tcp": True, "udp": True, "session_seconds": 2,
                  "pool": {"Backends": [{"Address": "127.0.0.1", "Port": echo_port}]}}
        stream_id = mutate("POST", stream_path, stream, "stream.create")
        wait_for(lambda: tcp_echo(stream_port, b"tcp-qualification") == b"tcp-qualification", "TCP stream forwarding")
        wait_for(lambda: udp_echo(stream_port, b"udp-qualification") == b"udp-qualification", "UDP stream forwarding")
        # Omitting advanced fields during an ordinary enable/disable edit must
        # not remove the write-only upstream header.
        proxy.pop("upstream")
        proxy["disabled"] = True
        mutate("PUT", proxy_path + "/" + proxy_id, proxy, "proxy.update", proxy_id)
        wait_for(lambda: http_traffic(traffic_port, "proxy.test")[1] != b"npmi-proxy-fixture:fixture-key", "disabled proxy removed from traffic")
        proxy["disabled"] = False
        mutate("PUT", proxy_path + "/" + proxy_id, proxy, "proxy.update", proxy_id)
        wait_for(lambda: http_traffic(traffic_port, "proxy.test") == (200, b"npmi-proxy-fixture:fixture-key"), "re-enabled proxy retains header")
        mutate("DELETE", stream_path + "/" + stream_id, None, "stream.delete", stream_id)
        def stream_closed():
            try:
                with socket.create_connection(("127.0.0.1", stream_port), timeout=0.5):
                    return False
            except ConnectionRefusedError:
                return True
        wait_for(stream_closed, "removed stream listener")
        mutate("DELETE", proxy_path + "/" + proxy_id, None, "proxy.delete", proxy_id)
        mutate("DELETE", dead_path + "/" + dead_id, None, "dead_host.delete", dead_id)
        for path in (proxy_path, dead_path, stream_path):
            status, data = admin("GET", path)
            require(status == 200 and data == {"revision": revision, "items": []}, "Deleted category resource remains")
    return revision, events


if __name__ == "__main__":
    # Independent protocol fixture verification, not application qualification.
    with fixtures() as (web, echo):
        require(http_traffic(web, "fixture.test", {"X-Application-Key": "fixture-key"}) == (200, b"npmi-proxy-fixture:fixture-key"), "HTTP fixture failed")
        require(tcp_echo(echo, b"tcp-fixture") == b"tcp-fixture", "TCP fixture failed")
        require(udp_echo(echo, b"udp-fixture") == b"udp-fixture", "UDP fixture failed")
    print("PASS: independent HTTP, TCP and UDP fixture protocols")
