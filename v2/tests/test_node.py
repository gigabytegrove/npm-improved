#!/usr/bin/env python3
"""Disposable native executable qualification; never uses existing node data."""
import http.client
import http.cookies
import json
import os
import pathlib
import secrets
import shutil
import signal
import socket
import sqlite3
import ssl
import subprocess
import sys
import tempfile
import time

from service_categories import exercise_services, stream_module


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def wait_for(check, description, timeout=30):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            if check():
                return
        except (OSError, http.client.HTTPException, ssl.SSLError):
            pass
        time.sleep(0.15)
    raise RuntimeError(f"Timed out: {description}")


def main(binary):
    nginx = shutil.which("nginx")
    require(nginx is not None, "NGINX is required")
    binary = str(pathlib.Path(binary).resolve(strict=True))
    # Reserve two distinct ports before releasing either reservation.
    with socket.socket() as a, socket.socket() as b:
        a.bind(("127.0.0.1", 0))
        b.bind(("127.0.0.1", 0))
        admin_port, traffic_port = a.getsockname()[1], b.getsockname()[1]
    origin = f"https://127.0.0.1:{admin_port}"
    password = secrets.token_urlsafe(32)
    cookies = {}
    csrf = ""
    process = None
    with tempfile.TemporaryDirectory(prefix="npmi-node-") as directory:
        root = pathlib.Path(directory) / "data"
        root.mkdir(mode=0o700)
        logs = pathlib.Path(directory) / "process.log"
        env = {k: v for k, v in os.environ.items() if not k.startswith("NPMI_")}
        env.update(NPMI_DATA_ROOT=str(root), NPMI_NGINX_CONFIG=str(root / "runtime/active.conf"),
                   NPMI_NGINX_BIN=nginx, NPMI_DATABASE_NODE="qualification-node",
                   NPMI_INITIAL_ADMIN="qualification-admin", NPMI_ADMIN_ADDR=f"127.0.0.1:{admin_port}",
                   NPMI_ADMIN_TRANSPORT="https", NPMI_ADMIN_ORIGIN=origin,
                   NPMI_HTTP_BIND="127.0.0.1", NPMI_HTTP_PORT=str(traffic_port),
                   NPMI_STREAM_MODULE=stream_module(nginx))
        subprocess.run([binary, "setup-test-node"], input=password.encode(), env=env,
                       check=True, timeout=60, stdout=subprocess.DEVNULL)
        require(not (root / ".setup-incomplete").exists(), "Incomplete setup marker remains")
        dbfile = root / "db/npmi.sqlite3"
        require(dbfile.is_file(), "Persistent SQLite database missing")
        # An existing node must refuse another setup without changing its DB.
        prior = dbfile.read_bytes()
        duplicate = subprocess.run([binary, "setup-test-node"], input=password.encode(), env=env,
                                   timeout=20, capture_output=True)
        require(duplicate.returncode != 0 and dbfile.read_bytes() == prior, "Setup overwrote existing database")

        def start(log):
            return subprocess.Popen([binary], env=env, stdout=log, stderr=log, start_new_session=True)

        def stop(p):
            if p is None or p.poll() is not None:
                return
            p.send_signal(signal.SIGTERM)
            try:
                p.wait(timeout=15)
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)
                p.wait(timeout=5)
                raise RuntimeError("Supervisor shutdown exceeded bound")
            require(p.returncode == 0, "Supervisor exited unsuccessfully")

        def admin(method, path, body=None, *, authenticated=True, csrf_override=None, origin_override=None):
            context = ssl.create_default_context(cafile=str(root / "admin-bootstrap.pem"))
            connection = http.client.HTTPSConnection("127.0.0.1", admin_port, context=context, timeout=90)
            headers = {"Origin": origin if origin_override is None else origin_override}
            if authenticated and cookies:
                headers["Cookie"] = "; ".join(f"{k}={v}" for k, v in cookies.items())
            if authenticated and csrf:
                headers["X-CSRF-Token"] = csrf if csrf_override is None else csrf_override
            if body is not None:
                headers["Content-Type"] = "application/json"
                body = json.dumps(body).encode()
            try:
                connection.request(method, path, body, headers)
                response = connection.getresponse()
                raw = response.read()
                for k, v in response.getheaders():
                    if k.lower() == "set-cookie":
                        jar = http.cookies.SimpleCookie()
                        jar.load(v)
                        for name, item in jar.items():
                            if item["max-age"] == "0" or not item.value:
                                cookies.pop(name, None)
                            else:
                                cookies[name] = item.value
                parsed = json.loads(raw) if raw and response.getheader("Content-Type", "").startswith("application/json") else None
                return response.status, parsed
            finally:
                connection.close()

        def ready():
            if process.poll() is not None:
                raise RuntimeError("Supervisor exited before readiness")
            if not (root / "admin-bootstrap.pem").is_file():
                return False
            status, data = admin("GET", "/healthz", authenticated=False)
            return status == 200 and data["database"] == "reachable" and data["configuration"] == "verified"

        def traffic():
            conn = http.client.HTTPConnection("127.0.0.1", traffic_port, timeout=3)
            try:
                conn.request("GET", "/", headers={"Host": "qualification.test"})
                res = conn.getresponse()
                res.read()
                return res.status, res.getheader("Location")
            finally:
                conn.close()

        api = "/api/v2/redirection-hosts"
        login = "/api/v2/auth/login"
        with logs.open("wb") as log:
            try:
                process = start(log)
                wait_for(ready, "Admin and managed NGINX readiness")
                require(admin("GET", api, authenticated=False)[0] == 401, "Unauthenticated read allowed")
                require(admin("POST", login, {"username": "qualification-admin", "password": password}, authenticated=False, origin_override="https://evil.invalid")[0] == 403, "Cross-origin login accepted")
                require(admin("POST", login, {"username": "qualification-admin", "password": "wrong-password"}, authenticated=False)[0] == 401, "Wrong password accepted")
                status, result = admin("POST", login, {"username": "qualification-admin", "password": password}, authenticated=False)
                require(status == 200 and result["role"] == "administrator", "Real password login failed")
                csrf = result["csrf_token"]
                require("__Host-npmi-session" in cookies and cookies.get("__Host-npmi-csrf") == csrf, "Session/CSRF cookies missing")
                status, result = admin("GET", api)
                require(status == 200 and result == {"revision": 0, "hosts": []}, "Incorrect initial host inventory")
                host = {"names": ["qualification.test"], "destination": "https://prior.example/", "code": 302}
                require(admin("POST", api, {"revision": 0, "host": host}, csrf_override="wrong")[0] == 403, "Invalid CSRF accepted")
                status, result = admin("POST", api, {"revision": 0, "host": host})
                require(status == 201 and result["revision"] == 1, "Create/activate failed")
                host_id = result["id"]
                wait_for(lambda: traffic() == (302, "https://prior.example/"), "created redirect traffic")
                require(admin("POST", api, {"revision": 0, "host": host})[0] == 409, "Stale revision accepted")
                host["destination"] = "https://next.example/"
                status, result = admin("PUT", f"{api}/{host_id}", {"revision": 1, "host": host})
                require(status == 200 and result["revision"] == 2 and result["id"] == host_id, "Update/activate failed")
                wait_for(lambda: traffic() == (302, "https://next.example/"), "updated redirect traffic")
                stop(process)
                process = None
                process = start(log)
                wait_for(ready, "restart readiness")
                require(admin("GET", api)[0] == 200, "Persistent session lost on restart")
                wait_for(lambda: traffic() == (302, "https://next.example/"), "persistent redirect traffic")
                require(admin("DELETE", f"{api}/{host_id}", {"revision": 2})[0] == 400, "Unconfirmed deletion accepted")
                status, result = admin("DELETE", f"{api}/{host_id}", {"revision": 2, "confirm_id": host_id})
                require(status == 200 and result["revision"] == 3, "Delete/activate failed")
                wait_for(lambda: traffic()[1] != "https://next.example/", "removed redirect no longer serves old destination")
                final_revision, category_audit = exercise_services(admin, wait_for, traffic_port, 3)
                old_cookies = dict(cookies)
                require(admin("POST", "/api/v2/auth/logout", {})[0] == 204, "Logout failed")
                cookies.update(old_cookies)
                require(admin("GET", api)[0] == 401, "Revoked session replay accepted")
                stop(process)
                process = None
                with sqlite3.connect(f"file:{dbfile}?mode=ro", uri=True) as db:
                    require(db.execute("SELECT revision FROM npmi_config").fetchone() == (final_revision,), "Incorrect durable revision")
                    audit = db.execute("SELECT action,config_revision,outcome FROM npmi_audit ORDER BY config_revision").fetchall()
                    require(audit == [("redirect.create", 1, "committed"), ("redirect.update", 2, "committed"), ("redirect.delete", 3, "committed")] + category_audit, "Audit/config divergence")
                    require(db.execute("SELECT COUNT(*) FROM npmi_sessions").fetchone() == (0,), "Revoked session retained")
                require(not (root / "runtime/activation.intent").exists(), "Recovery intent remains")
                require(not (root / "runtime/rollback.conf").exists(), "Rollback remains")
            except Exception:
                log.flush()
                # Process logs are not emitted automatically; they can contain
                # diagnostics. The fixture uses no real credentials or URLs.
                print("Native test-node lifecycle failed", file=sys.stderr)
                raise
            finally:
                stop(process)
    print("PASS: fresh setup, real password login, CSRF, all routing categories, live HTTP/TCP/UDP traffic, restart, audit and logout")


if __name__ == "__main__":
    require(len(sys.argv) == 2, "usage: test_node.py /path/to/npmi")
    main(sys.argv[1])
