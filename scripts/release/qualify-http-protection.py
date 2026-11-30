#!/usr/bin/env python3
"""Loopback-only real Nginx regression for application asset bursts."""
import collections
import concurrent.futures
import http.client
import json
import os
import pathlib
import socket
import subprocess
import tempfile
import time
from contextlib import closing

APP = pathlib.Path(os.environ.get("NPMI_TEST_APP", "/app"))
RENDER = """
import fs from 'node:fs';
import path from 'node:path';
import {renderProtectionFiles} from './lib/protection.js';
for (const [name, content] of Object.entries(renderProtectionFiles(
    {value:'standard', meta:JSON.parse(process.argv[2])}
))) fs.writeFileSync(path.join(process.argv[1], name), content);
"""


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


with tempfile.TemporaryDirectory(prefix="npmi-protection-lab-") as directory:
    root = pathlib.Path(directory)
    root.chmod(0o755)
    payload = b'console.log("ok");'
    assets = [
        "/web/modules/player/plugin.js",
        "/web/home.6f5c86d430f38b204798.chunk.js",
        "/ui3/ui3.js",
        "/web/style.css",
    ]
    for asset in assets:
        file = root / asset.lstrip("/")
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_bytes(payload)
    with closing(socket.socket()) as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]

    def render(meta):
        subprocess.run(
            ["node", "--input-type=module", "-e", RENDER, directory, json.dumps(meta)],
            cwd=APP, check=True,
        )

    def server(host, extra=""):
        return (
            f"server {{ listen 127.0.0.1:{port}; server_name {host}; "
            f"{extra} location / {{ root {root}; }} }}"
        )

    standard = f"include {root}/standard.conf;"
    aggressive = f"include {root}/aggressive.conf;"
    off = "limit_req zone=npm_protection_off burst=1 nodelay; limit_conn npm_protection_off_conn 1;"
    config = f"""worker_processes 2;
pid {root}/nginx.pid;
error_log {root}/error.log warn;
events {{ worker_connections 1024; }}
http {{
    access_log off;
    include {root}/policy.conf;
    {server("legacy.test")}
    {server("standard.test")}
    {server("explicit.test", standard)}
    {server("aggressive.test", aggressive)}
    {server("off.test", off)}
    {server("custom-inherit.test")}
    {server("custom-explicit.test", standard)}
}}"""
    (root / "nginx.conf").write_text(config)
    command = ["nginx", "-p", directory, "-c", str(root / "nginx.conf")]
    render(dict(standard_requests_per_second=30, standard_burst=60, standard_connections=40))
    subprocess.run(command + ["-t"], check=True)
    process = subprocess.Popen(command + ["-g", "daemon off;"])

    def burst(host, count=300, source="127.0.0.2"):
        def request(index):
            client = http.client.HTTPConnection(
                "127.0.0.1", port, timeout=10, source_address=(source, 0)
            )
            try:
                client.request("GET", assets[index % len(assets)], headers={"Host": host})
                response = client.getresponse()
                body = response.read()
                if response.status == 200:
                    require(body == payload, "Asset response changed")
                return response.status
            finally:
                client.close()
        with concurrent.futures.ThreadPoolExecutor(max_workers=16) as pool:
            result = dict(collections.Counter(pool.map(request, range(count))))
        print(host, source, result, flush=True)
        require(set(result) <= {200, 429}, "Unexpected status")
        return result

    def reload(meta):
        render(meta)
        subprocess.run(command + ["-t"], check=True)
        subprocess.run(command + ["-s", "reload"], check=True)
        time.sleep(0.5)

    try:
        time.sleep(0.5)
        require(burst("legacy.test").get(429, 0) > 0, "Old failure not reproduced")
        reload({})
        for host in ("standard.test", "explicit.test", "off.test"):
            require(burst(host) == {200: 300}, "Legitimate asset burst rejected")
        require(burst("aggressive.test").get(429, 0) > 0, "Aggressive stopped enforcing")
        require(burst("aggressive.test", source="127.0.0.1") == {200: 300}, "Trusted source blocked")
        reload(dict(standard_requests_per_second=1, standard_burst=10, standard_connections=128))
        for host in ("custom-inherit.test", "custom-explicit.test"):
            result = burst(host, 40)
            require(result.get(200, 0) > 0 and result.get(429, 0) > 0, "Custom limits not enforced")
        print("PASS: real Nginx asset bursts, inheritance, explicit profiles, trusted sources and custom limits")
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=15)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
