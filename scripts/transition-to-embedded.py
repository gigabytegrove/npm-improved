#!/usr/bin/env python3
"""One-time migration from legacy NPMi Compose deployments to embedded updates.

No service, watcher, timer, additional container or host updater is installed.
The old installation is retained until health, data and identity are verified.
"""
import argparse
import fcntl
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import shutil
import socket
import sqlite3
import stat
import subprocess
import sys
import tempfile
import time
import urllib.request

ROOT = Path("/opt/npm-improved")
NAME = "npm-improved"
IMAGE = "ghcr.io/gigabytegrove/npm-improved"
VERSION = "v1.8.4"
LABEL = "io.gigabytegrove.npmi.deployment"
ACTIVE = {"preflight", "pulling", "staging", "restarting", "verifying", "rolling_back"}
INTERNAL_ENV = {"NPM_IMAGE", "NPM_HOST_PROJECT_DIR", "NPM_DOCKER_NETWORK_MODE",
                "NPM_ADMIN_PORT", "COMPOSE_PROJECT_NAME", "COMPOSE_FILE", "NPM_FIREWALL_IMAGE"}
MOUNTS = {"/data": "data", "/etc/letsencrypt": "letsencrypt"}

def require(condition, message):
    if not condition:
        raise RuntimeError(message)

def run(*argv, capture=False, timeout=120, check=True):
    return subprocess.run([str(x) for x in argv], check=check, timeout=timeout,
                          text=True, stdout=subprocess.PIPE if capture else None,
                          stderr=subprocess.PIPE if capture else None)

def output(*argv, timeout=60):
    return run(*argv, capture=True, timeout=timeout).stdout.strip()

def inspect(cid):
    return json.loads(output("docker", "inspect", cid))[0]

def labels(c):
    return c["Config"].get("Labels") or {}

def environment(service):
    value = service.get("environment") or {}
    if isinstance(value, dict):
        return dict(value)
    return dict(item.split("=", 1) if "=" in item else (item, None) for item in value)

def project_ids(project):
    return output("docker", "ps", "-aq", "--no-trunc", "--filter",
                  "label=com.docker.compose.project=" + project).splitlines()

def replace_root(value, old, new=ROOT):
    if isinstance(value, str):
        before = str(old)
        return str(new) + value[len(before):] if value == before or value.startswith(before + "/") else value
    if isinstance(value, list):
        return [replace_root(v, old, new) for v in value]
    if isinstance(value, dict):
        return {k: replace_root(v, old, new) for k, v in value.items()}
    return value

def port_for(app):
    old = int(environment(app).get("NPM_ADMIN_PORT") or 81)
    result = set()
    for row in app.get("ports") or []:
        target = int(row["target"])
        published = str(row.get("published", target))
        require(published.isdecimal() and row.get("host_ip", "") in ("", "0.0.0.0", "::"),
                "Restricted or nonstandard port mapping cannot be converted automatically")
        if target == old and row.get("protocol", "tcp") == "tcp":
            result.add(int(published))
        else:
            require(int(published) == target, "Remapped web or stream port cannot be preserved with host networking")
    require(len(result) <= 1, "Ambiguous management port")
    admin = next(iter(result), old)
    require(1 <= admin <= 65535 and admin not in (80, 443, 3000), "Invalid management port")
    return admin

def candidate_model(raw, resolved, old):
    require(set(resolved["services"]) <= {"app", "firewall", "db"} and "app" in resolved["services"],
            "Unknown additional services require explicit review")
    app = resolved["services"]["app"]
    require(app.get("network_mode") in (None, "", "bridge", "host"), "Unsupported existing network mode")
    require(not (set(app.get("networks") or {}) - {"default"}), "Custom networks require explicit conversion")
    require(not app.get("entrypoint") and not app.get("command"), "Custom entrypoint or command is not supported")
    admin = port_for(app)
    model = replace_root(raw, old)
    model["name"] = NAME
    model["services"].pop("firewall", None)
    model.pop("networks", None)
    new = model["services"]["app"]
    for key in ("ports", "networks", "build"):
        new.pop(key, None)
    deps = new.pop("depends_on", {}) or {}
    require(not (set(deps) - {"firewall", "db"}), "Unexpected dependency")
    if "db" in model["services"]:
        new["depends_on"] = {"db": {"condition": "service_healthy"}}
    new.update(container_name=NAME, network_mode="host", image="${NPM_IMAGE}")
    new["cap_add"] = list(dict.fromkeys([*(new.get("cap_add") or []), "NET_ADMIN"]))
    new["environment"] = environment(new)
    new["environment"].update(NPM_DOCKER_NETWORK_MODE="host",
                              NPM_HOST_PROJECT_DIR=str(ROOT), NPM_ADMIN_PORT=str(admin))
    # Use fully resolved mounts to preserve exact sources, access modes and
    # bind options. Remove only the superseded socket/project bindings.
    volumes = replace_root(app.get("volumes") or [], old)
    require(all(isinstance(x, dict) and x.get("type") == "bind" for x in volumes),
            "Named volumes require a verified volume-to-bind transition")
    volumes = [x for x in volumes if x.get("target") not in
               ("/var/run/docker.sock", "/run/npm-improved/project")]
    for target, source in (("/var/run/docker.sock", "/var/run/docker.sock"),
                           ("/run/npm-improved/project", str(ROOT))):
        volumes.append({"type": "bind", "source": source, "target": target,
                        "bind": {"create_host_path": False}})
    new["volumes"] = volumes
    new["healthcheck"] = {"test": ["CMD", "/usr/bin/check-health"],
                          "interval": "10s", "timeout": "8s", "retries": 12, "start_period": "30s"}
    if "db" in model["services"]:
        database = resolved["services"]["db"]
        image = database.get("image", "")
        mysql = image.startswith(("mariadb:", "mariadb@", "mysql:", "mysql@", "docker.io/library/mariadb:", "docker.io/library/mysql:"))
        postgres = image.startswith(("postgres:", "postgres@", "docker.io/library/postgres:"))
        require(mysql or postgres, "Unknown bundled database image")
        port = 3306 if mysql else 5432
        prefix = "DB_MYSQL_" if mysql else "DB_POSTGRES_"
        db = model["services"]["db"]
        require(not database.get("build") and not database.get("network_mode"), "Nonstandard bundled database networking")
        require(not (set(database.get("networks") or {}) - {"default"}), "Custom database network requires explicit review")
        published = database.get("ports") or []
        require(len(published) <= 1, "Multiple bundled database port mappings require explicit review")
        if published:
            mapping = published[0]
            require(int(mapping["target"]) == port and mapping.get("protocol", "tcp") == "tcp" and
                    mapping.get("host_ip", "") in ("127.0.0.1", ""), "Unexpected bundled database port mapping")
            port_on_host = int(mapping.get("published", port))
        else:
            port_on_host = port
        require(1 <= port_on_host <= 65535 and port_on_host not in (80, 443, 3000, admin), "Database port conflicts with NPMi")
        db.pop("networks", None)
        db["network_mode"] = "bridge"
        db["ports"] = [{"host_ip": "127.0.0.1", "target": port, "published": str(port_on_host), "protocol": "tcp"}]
        db["container_name"] = NAME + "-db"
        # The application no longer resolves Compose's bridge-only db alias.
        # Existing explicitly external DB hosts are preserved.
        if environment(app).get(prefix + "HOST") == "db":
            new["environment"][prefix + "HOST"] = "127.0.0.1"
            new["environment"][prefix + "PORT"] = str(port_on_host)
    return model

def candidate_env(text, image):
    kept = []
    for line in text.splitlines():
        match = re.match(r"^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=", line)
        if not match or match.group(1) not in {"NPM_IMAGE", "NPM_HOST_PROJECT_DIR",
                                              "COMPOSE_PROJECT_NAME", "COMPOSE_FILE", "NPM_FIREWALL_IMAGE"}:
            kept.append(line)
    return "\n".join(kept + ["NPM_IMAGE=" + image, "NPM_HOST_PROJECT_DIR=" + str(ROOT),
                            "COMPOSE_PROJECT_NAME=" + NAME]) + "\n"

def compose(root, project, files, env, *args):
    command = ["docker", "compose", "--project-directory", str(root), "-p", project]
    for file in files:
        command += ["-f", str(file)]
    return [*command, "--env-file", str(env), *args]

def model(root, project, files, env, raw=False):
    flags = ["--no-interpolate", "--no-normalize", "--no-path-resolution", "--no-env-resolution"] if raw else []
    return json.loads(output(*compose(root, project, files, env, "config", "--format", "json", *flags)))

def atomic(path, data, mode=0o600):
    fd, name = tempfile.mkstemp(prefix=".npmi-write-", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as handle:
            os.fchmod(handle.fileno(), mode)
            handle.write(data)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(name, path)
        fd = os.open(path.parent, os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
    finally:
        Path(name).unlink(missing_ok=True)

def check_regular(path):
    require(path.is_file() and not path.is_symlink(), "Missing or unsafe file: " + str(path))

def identity(root, filename):
    dbpath = root / "data" / filename
    check_regular(dbpath)
    with sqlite3.connect(dbpath.as_uri() + "?mode=ro", uri=True, timeout=10) as db:
        require(db.execute("PRAGMA quick_check").fetchall() == [("ok",)], "SQLite integrity check failed")
        tables = {x[0] for x in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        counts = {name: db.execute('SELECT count(*) FROM "' + name + '"').fetchone()[0]
                  for name in ("user", "proxy_host", "redirection_host", "dead_host", "stream",
                               "certificate", "access_list") if name in tables}
        row = None
        if "setting" in tables:
            db.row_factory = sqlite3.Row
            found = db.execute("SELECT * FROM setting WHERE id='instance-sync'").fetchone()
            if found:
                row = dict(found)
                row["meta"] = json.loads(row["meta"])
        secret = root / "data/cluster-secret"
        digest = None
        if secret.exists():
            check_regular(secret)
            digest = hashlib.sha256(secret.read_bytes()).hexdigest()
        return counts, row, digest

def verify_identity(before, after):
    for key, count in before[0].items():
        require(after[0].get(key) == count, "Persistent row count changed: " + key)
    if before[1] is not None:
        require(after[1] is not None and before[1]["value"] == after[1]["value"], "NPMX setting changed")
        for key in ("node_id", "role", "primary_url", "public_url", "node_name", "interval_seconds"):
            require(before[1]["meta"].get(key) == after[1]["meta"].get(key), "NPMX identity changed: " + key)
        peers = lambda row: {p["node_id"] for p in row["meta"].get("peers", []) if p.get("node_id")}
        require(peers(before[1]) <= peers(after[1]), "NPMX peer membership changed")
    require(before[2] == after[2], "NPMX cluster credential changed")

# Read the real backend connection rather than guessing from Compose mode.
# Only a digest of connection configuration leaves the running application.
DB_PROBE = r"""
import fs from "node:fs";
import crypto from "node:crypto";
import db from "/app/db.js";
import { configGet, getDatabaseRuntime, isSqlite, isMysql, isPostgres } from "/app/lib/config.js";
const digest = data => crypto.createHash("sha256").update(data).digest("hex");
const files = fs.readdirSync("/app/migrations").filter(name => name.endsWith(".js")).sort();
const schema = digest(JSON.stringify(files.map(name => [name, digest(fs.readFileSync("/app/migrations/" + name))])));
const engine = isSqlite() ? "sqlite" : isMysql() ? "mysql" : isPostgres() ? "postgres" : "unknown";
try {
  const config = configGet("database");
  const counts = {};
  for (const table of ["user","proxy_host","redirection_host","dead_host","stream","certificate","access_list"]) {
    if (await db().schema.hasTable(table)) counts[table] = Number((await db()(table).count({count:"*"}).first()).count);
  }
  const row = await db()("setting").where({id:"instance-sync"}).first() || null;
  if (row && typeof row.meta === "string") row.meta = JSON.parse(row.meta);
  console.log("NPMI_DATABASE_PROBE=" + JSON.stringify({engine, shared:Boolean(getDatabaseRuntime().shared),
    schema, connection:digest(JSON.stringify(config)), filename:config.knex?.connection?.filename || null,
    host:config.host || null, name:config.name || null, user:config.user || null, port:config.port || null, counts, identity:row}));
} finally { await db().destroy(); }
"""

# Historical S6 service PATH is initialized by /init, not docker exec.
# Use the same environment loader as S6 overlay 3.2.3.0, without
# depending on the with-contenv interpreter finding its own commands.
DB_PROBE_LAUNCHER = r"""
set -eu
export PATH="/command:${PATH:-/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin}"
runner='
set -eu
node_path="$(command -v node)" || {
    echo "NPMi database probe: Node unavailable in backend environment" >&2
    exit 127
}
exec "$node_path" --input-type=module -e "$1"
'
if [ "${S6_KEEP_ENV:-0}" = 0 ]; then
    envdir="$(command -v s6-envdir)" || {
        echo "NPMi database probe: S6 environment loader unavailable" >&2
        exit 127
    }
    test -d /run/s6/container_environment || {
        echo "NPMi database probe: S6 container environment directory missing" >&2
        exit 1
    }
    exec /usr/bin/env -i PATH="$PATH" "$envdir" -Lf -- /run/s6/container_environment \
        /bin/bash -c "$runner" npmi-database-probe "$1"
fi
exec /bin/bash -c "$runner" npmi-database-probe "$1"
"""

def probe_database(cid):
    probe = run("docker", "exec", "--user", "0:0", "--workdir", "/app", cid,
                "/bin/bash", "-c", DB_PROBE_LAUNCHER, "npmi-database-probe", DB_PROBE,
                capture=True, check=False, timeout=120)
    require(probe.returncode == 0,
            "Database probe failed (exit " + str(probe.returncode) + "): " +
            (probe.stderr.strip()[-2000:] or "No stderr returned by Docker"))
    result = probe.stdout
    records = [line.removeprefix("NPMI_DATABASE_PROBE=") for line in result.splitlines()
               if line.startswith("NPMI_DATABASE_PROBE=")]
    require(len(records) == 1, "Could not verify existing database configuration")
    db = json.loads(records[0])
    require(db["engine"] in ("sqlite", "mysql", "postgres"), "Unsupported active database engine")
    require(not db["shared"], "Shared MySQL requires coordinated maintenance across all database nodes")
    return db

def external_identity(root, probe):
    secret = root / "data/cluster-secret"
    if secret.exists():
        check_regular(secret)
    return probe["counts"], probe["identity"], hashlib.sha256(secret.read_bytes()).hexdigest() if secret.exists() else None

def database_filename(c, root, resolved_filename=None):
    # The caller has queried the running backend's actual configuration.
    # Do not second-guess a runtime selection with conflicting environment.
    require(isinstance(resolved_filename, str) and resolved_filename,
            "Could not resolve the active SQLite database filename")
    p = Path(resolved_filename)
    require(p.is_absolute() and p.is_relative_to("/data") and ".." not in p.parts,
            "Database must reside inside the preserved data mount")
    name = p.relative_to("/data")
    require((root / "data" / name).resolve() == root / "data" / name, "Unsafe database path")
    return name

def health(cid, expected=None, embedded=False, timeout=240):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        c = inspect(cid)
        if not c["State"]["Running"]:
            raise RuntimeError("Application container exited")
        if run("docker", "exec", cid, "/usr/bin/check-health", capture=True, check=False, timeout=15).returncode == 0:
            if expected is None or environment({"environment": c["Config"]["Env"]}).get("NPM_BUILD_VERSION", "").lstrip("v") == expected.lstrip("v"):
                run("docker", "exec", cid, "nginx", "-t")
                if not embedded:
                    return
                ready = run("docker", "exec", cid, "cat", "/run/npm-improved/embedded-updater-ready.json",
                            capture=True, check=False)
                if ready.returncode == 0 and json.loads(ready.stdout).get("ready") is True:
                    return
        time.sleep(2)
    raise RuntimeError("Application health verification timed out")

def units_for(root):
    unit = "npm-improved-update-" + hashlib.sha256(str(root).encode()).hexdigest()[:12]
    return unit, [unit + ".path", unit + "-maintenance.timer"], [unit + ".service", unit + "-maintenance.service"]

def systemd_active(unit):
    state = run("systemctl", "show", "--property=ActiveState", "--value", unit, capture=True, check=False)
    return state.returncode == 0 and state.stdout.strip() in {"active", "activating", "reloading", "deactivating"}


def own_native_job(unit):
    job = unit + ".service"
    require(Path("/run/systemd/system").is_dir(), "Native handoff requires systemd")
    group = output("systemctl", "show", "--property=ControlGroup", "--value", job)
    require(group.startswith("/") and group != "/", "Native updater service has no control group")
    paths = [row.split(":", 2)[-1] for row in Path("/proc/self/cgroup").read_text().splitlines()]
    require(any(path == group or path.startswith(group + "/") for path in paths), "Transition is not running inside the authorized native updater service")
    return job

def resolve_release():
    req = urllib.request.Request("https://api.github.com/repos/gigabytegrove/npm-improved/releases/tags/" + VERSION,
                                 headers={"User-Agent": "NPMi-transition", "Accept": "application/vnd.github+json"})
    with urllib.request.urlopen(req, timeout=30) as res:
        release = json.loads(res.read(2 * 1024 * 1024))
    require(release.get("tag_name") == VERSION and not release.get("draft") and not release.get("prerelease"),
            "The stable release has not been published")
    commit = release.get("target_commitish", "")
    require(re.fullmatch(r"[a-f0-9]{40}", commit), "Published release does not identify an immutable source revision")
    run("docker", "pull", IMAGE + ":" + VERSION, timeout=1800)
    image = json.loads(output("docker", "image", "inspect", IMAGE + ":" + VERSION))[0]
    metadata = image["Config"]["Labels"]
    require(metadata.get(LABEL) == "self-contained-host" and
            metadata.get("org.opencontainers.image.version", "").lstrip("v") == VERSION.lstrip("v") and
            metadata.get("org.opencontainers.image.revision") == commit and
            0 < len(image["RootFS"]["Layers"]) <= 100, "Unqualified release image")
    matches = [d for d in image.get("RepoDigests") or [] if d.startswith(IMAGE + "@sha256:")]
    require(len(matches) >= 1, "Image does not have an immutable registry digest")
    return matches[0]

class DockerConnection(http.client.HTTPConnection):
    def __init__(self):
        super().__init__("localhost", timeout=90)

    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.settimeout(self.timeout)
        self.sock.connect("/var/run/docker.sock")


def engine(method, path, payload=None):
    conn = DockerConnection()
    try:
        data = None if payload is None else json.dumps(payload).encode()
        conn.request(method, path, body=data, headers={"Content-Type": "application/json"})
        response = conn.getresponse()
        raw = response.read(8 * 1024 * 1024)
        require(200 <= response.status < 300,
                "Docker Engine request failed: " + method + " " + path.split("?")[0] + " (" + str(response.status) + ")")
        return json.loads(raw) if raw else None
    finally:
        conn.close()


def create_payload(old, old_image, new_image, app, root, token):
    old_cfg, old_defaults, new_defaults = old["Config"], old_image["Config"], new_image["Config"]
    require(all(old_cfg.get(k) == old_defaults.get(k) for k in ("Entrypoint", "Cmd")),
            "Custom entrypoint or command would bypass the incoming startup gate")
    config = {k: v for k, v in old_cfg.items()
              if k not in {"Image", "Env", "Labels", "Hostname", "Entrypoint", "Cmd", "Healthcheck", "ExposedPorts", "Volumes"}
              and v != old_defaults.get(k)}
    hostname = old_cfg.get("Hostname")
    if hostname and hostname not in (old["Id"], old["Id"][:12]):
        config["Hostname"] = hostname
    current_env = environment({"environment": old_cfg.get("Env")})
    defaults = environment({"environment": old_defaults.get("Env")})
    env = environment({"environment": new_defaults.get("Env")})
    for key, value in current_env.items():
        if key not in {"NPM_BUILD_VERSION", "NPM_BUILD_DATE", "NPM_BUILD_COMMIT", "NPMI_REPLACEMENT_ID", "NPMI_LEGACY_TRANSITION_ID"}:
            if key not in defaults or defaults[key] != value:
                env[key] = replace_root(value, root)
    env.update({k: v for k, v in environment(app).items() if v is not None})
    env["NPMI_LEGACY_TRANSITION_ID"] = token
    config["Env"] = [f"{k}={v}" for k, v in env.items()]
    metadata = dict(new_defaults.get("Labels") or {})
    for key, value in (old_cfg.get("Labels") or {}).items():
        if not key.startswith(("org.opencontainers.image.", "io.gigabytegrove.npmi.", "com.docker.compose.")):
            metadata[key] = value
    metadata.update({
        "com.docker.compose.project": NAME,
        "com.docker.compose.service": "app",
        "com.docker.compose.project.working_dir": str(ROOT),
        "com.docker.compose.project.config_files": str(ROOT / "compose.yaml"),
        "com.docker.compose.container-number": "1",
        "com.docker.compose.oneoff": "False",
        "com.docker.compose.image": new_image["Id"],
        "io.gigabytegrove.npmi.legacy-transition": token,
    })
    config.update(Image=new_image["Id"], Labels=metadata,
                  Healthcheck={"Test": ["CMD", "/usr/bin/check-health"], "Interval": 10_000_000_000,
                               "Timeout": 8_000_000_000, "Retries": 12, "StartPeriod": 30_000_000_000})
    host = dict(old["HostConfig"])
    require(not host.get("AutoRemove") and host.get("PidMode") != "host" and not host.get("Links"),
            "Unsupported legacy container isolation settings")
    for key in ("ContainerIDFile", "Binds", "Mounts", "PortBindings", "PublishAllPorts", "Links", "NetworkMode"):
        host.pop(key, None)
    mounts = []
    for volume in app.get("volumes", []):
        options = volume.get("bind") or {}
        require(set(options) <= {"create_host_path", "propagation", "selinux"}, "Unsupported bind mount options")
        require(not options.get("selinux"), "SELinux relabeling requires an explicit host migration")
        bind_options = {}
        if options.get("propagation"):
            bind_options["Propagation"] = options["propagation"]
        mounts.append({"Type": "bind", "Source": volume["source"], "Target": volume["target"],
                       "ReadOnly": bool(volume.get("read_only")), "BindOptions": bind_options})
    host.update(NetworkMode="host", Mounts=mounts, PortBindings={}, PublishAllPorts=False,
                CapAdd=list(dict.fromkeys([*(host.get("CapAdd") or []), "NET_ADMIN"])),
                RestartPolicy={"Name": "no", "MaximumRetryCount": 0}, AutoRemove=False)
    config["HostConfig"] = host
    return config


def create_database_candidate(old, service, token):
    # Preserve the original database image and process configuration. Only
    # storage path, loopback publishing and Compose ownership are relocated.
    cfg = dict(old["Config"])
    for key in ("Image", "Hostname", "Labels"):
        cfg.pop(key, None)
    metadata = {k: v for k, v in labels(old).items() if not k.startswith("com.docker.compose.")}
    metadata.update({"com.docker.compose.project": NAME, "com.docker.compose.service": "db",
                     "com.docker.compose.project.working_dir": str(ROOT),
                     "com.docker.compose.project.config_files": str(ROOT / "compose.yaml"),
                     "com.docker.compose.container-number": "1", "com.docker.compose.oneoff": "False",
                     "com.docker.compose.image": old["Image"],
                     "io.gigabytegrove.npmi.legacy-transition": token + "-db"})
    cfg.update(Image=old["Image"], Labels=metadata)
    host = dict(old["HostConfig"])
    require(not host.get("AutoRemove") and not host.get("Links") and host.get("PidMode") != "host",
            "Nonstandard database isolation settings")
    for key in ("Binds", "Mounts", "PortBindings", "PublishAllPorts", "Links", "NetworkMode", "ContainerIDFile"):
        host.pop(key, None)
    mounts = service.get("volumes") or []
    require(len(mounts) == 1 and mounts[0]["type"] == "bind", "Unexpected database replacement mounts")
    volume = mounts[0]
    require(Path(volume["source"]).is_relative_to(ROOT), "Unexpected database replacement path")
    port = service["ports"][0]
    require(port["host_ip"] == "127.0.0.1", "Database port must be restricted to loopback")
    host.update(NetworkMode="bridge", Mounts=[{"Type": "bind", "Source": volume["source"],
        "Target": volume["target"], "ReadOnly": False}],
        PortBindings={str(port["target"]) + "/tcp": [{"HostIp": "127.0.0.1", "HostPort": str(port["published"])}]},
        PublishAllPorts=False, RestartPolicy={"Name": "no", "MaximumRetryCount": 0})
    cfg["HostConfig"] = host
    result = engine("POST", "/containers/create?name=" + NAME + "-db", cfg)
    require(re.fullmatch(r"[a-f0-9]{64}", result["Id"]), "Invalid database container identity")
    return result["Id"]

def wait_database(cid):
    deadline = time.monotonic() + 240
    while time.monotonic() < deadline:
        state = inspect(cid)["State"]
        require(state["Running"], "Database service exited")
        if state.get("Health", {}).get("Status") == "healthy":
            return
        time.sleep(2)
    raise RuntimeError("Database service did not become healthy")

def find_candidate(token):
    found = output("docker", "ps", "-aq", "--no-trunc", "--filter",
                   "label=io.gigabytegrove.npmi.legacy-transition=" + token).splitlines()
    require(len(found) <= 1, "More than one migration candidate")
    return found[0] if found else None


def discover(selected):
    if selected:
        return inspect(selected)
    ids = output("docker", "ps", "-q", "--no-trunc", "--filter",
                 "label=com.docker.compose.service=app").splitlines()
    candidates = [inspect(cid) for cid in ids]
    candidates = [c for c in candidates if c["Config"]["Image"].startswith((IMAGE + ":", IMAGE + "@", "npm-improved:"))]
    require(len(candidates) == 1, "Expected exactly one running NPMi deployment; use --container to select one")
    return candidates[0]

def migrate(selected, from_native_updater=False):
    require(os.geteuid() == 0, "Run as root")
    os.umask(0o077)
    c = discover(selected)
    require(c["State"]["Running"], "Existing application must be running")
    require(c["Config"]["Image"].startswith((IMAGE + ":", IMAGE + "@", "npm-improved:")), "Not an NPMi application")
    require(labels(c).get(LABEL) != "self-contained-host", "This application already uses embedded updates")
    project = labels(c).get("com.docker.compose.project")
    old = Path(labels(c).get("com.docker.compose.project.working_dir", ""))
    require(project and old.is_absolute() and old.is_dir() and old.resolve() == old and old != Path("/"),
            "Invalid legacy Compose project")
    require(old == ROOT or (not ROOT.exists() and not ROOT.is_symlink() and
            old.stat().st_dev == ROOT.parent.stat().st_dev), "Canonical installation directory is occupied or on another filesystem")
    require(not ROOT.is_relative_to(old) or old == ROOT, "Cannot relocate a parent of the canonical installation")
    require(not os.path.ismount(old), "Installation root is a mountpoint")
    files = [Path(x) for x in labels(c).get("com.docker.compose.project.config_files", "").split(",") if x]
    require(files and all(f.is_absolute() for f in files), "Missing existing Compose configuration")
    base = [f for f in files if f.parent == old and f.name != "compose.firewall.yaml"]
    require(len(base) == 1, "Multiple application Compose files require explicit review")
    for f in files:
        check_regular(f)
    check_regular(old / ".env")
    for p in ("data", "letsencrypt"):
        require((old / p).is_dir() and not (old / p).is_symlink(), "Invalid persistent directory")
    for line in Path("/proc/self/mountinfo").read_text().splitlines():
        point = line.split()[4].replace(r"\040", " ")
        require(not point.startswith(str(old) + "/"), "Nested mount in installation must be preserved explicitly")
    mounts = {m["Destination"]: m for m in c["Mounts"]}
    for target, relative in MOUNTS.items():
        require(mounts.get(target, {}).get("Type") == "bind" and
                mounts[target]["Source"] == str(old / relative) and mounts[target]["RW"],
                "Unexpected persistent mount: " + target)
    ids = project_ids(project)
    others = [inspect(x) for x in ids if x != c["Id"]]
    firewalls = [x for x in others if labels(x).get("com.docker.compose.service") == "firewall"]
    databases = [x for x in others if labels(x).get("com.docker.compose.service") == "db"]
    require(len(firewalls) <= 1 and len(databases) <= 1 and len(others) == len(firewalls) + len(databases),
            "Unexpected project containers require explicit review")
    db_container = databases[0] if databases else None
    if project != NAME:
        require(not project_ids(NAME), "Canonical project name already in use")
    taken = run("docker", "inspect", NAME, capture=True, check=False)
    require(taken.returncode != 0 or json.loads(taken.stdout)[0]["Id"] == c["Id"], "Canonical container name already in use")
    db = probe_database(c["Id"])
    dbfile = database_filename(c, old, db["filename"]) if db["engine"] == "sqlite" else None
    before = identity(old, dbfile) if dbfile is not None else external_identity(old, db)
    resolved = model(old, project, files, old / ".env")
    raw = model(old, project, files, old / ".env", raw=True)
    candidate = candidate_model(raw, resolved, old)
    require(("db" in candidate["services"]) == bool(db_container), "Existing database service differs from Compose configuration")
    bundled = False
    if db_container:
        require(db_container["State"]["Running"], "Existing bundled database is not running")
        db_service = resolved["services"]["db"]
        volumes = db_service.get("volumes") or []
        require(len(volumes) == 1 and volumes[0]["type"] == "bind", "Bundled database requires its existing persistent bind mount")
        db_mount = volumes[0]
        target = db_mount["target"]
        require(target in ("/var/lib/mysql", "/var/lib/postgresql/data"), "Unrecognized bundled database data path")
        source = Path(db_mount["source"])
        require(source.is_relative_to(old) and source.is_dir() and source.resolve() == source,
                "Bundled database data must remain inside the existing installation")
        actual = db_container["Mounts"]
        require(len(actual) == 1 and actual[0]["Type"] == "bind" and actual[0]["RW"] and
                actual[0]["Source"] == str(source) and actual[0]["Destination"] == target,
                "Bundled database mount differs from Compose configuration")
        expected_engine = "mysql" if target == "/var/lib/mysql" else "postgres"
        db_config = environment(db_service)
        expected_name = db_config.get("MARIADB_DATABASE") or db_config.get("MYSQL_DATABASE") or db_config.get("POSTGRES_DB")
        expected_user = db_config.get("MARIADB_USER") or db_config.get("MYSQL_USER") or db_config.get("POSTGRES_USER")
        bundled = (db["engine"] == expected_engine and db["host"] in ("db", "127.0.0.1", "localhost") and
                   db["name"] == expected_name and db["user"] == expected_user)
        require(bundled or db["engine"] == "sqlite", "Cannot verify that the active database matches the bundled database service")
        # A complete stopped physical backup of the existing database
        # service is sufficient for rollback; do not duplicate its rows.
        if bundled and db["host"] == "db":
            require(not (old / "data/database-config.json").exists(),
                    "A runtime database override referencing the legacy db alias requires explicit review")
    require(all(environment({"environment": c["Config"]["Env"]}).get(k) == v for k, v in
                environment(resolved["services"]["app"]).items() if v is not None),
            "Existing Compose environment differs from the running application")
    expected_mounts = {v["target"]: v["source"] for v in resolved["services"]["app"].get("volumes", [])}
    require(expected_mounts == {m["Destination"]: m["Source"] for m in c["Mounts"] if m["Type"] == "bind"},
            "Existing Compose mounts differ from running application")
    require(all(m["Type"] == "bind" for m in c["Mounts"]), "Unexpected named or anonymous volume")
    if c["HostConfig"]["NetworkMode"] != "host":
        with socket.socket() as probe:
            probe.bind(("127.0.0.1", 3000))
    image = resolve_release()
    old_image = json.loads(output("docker", "image", "inspect", c["Image"]))[0]
    new_image = json.loads(output("docker", "image", "inspect", image))[0]
    token = os.urandom(16).hex()
    unit, watchers, jobs = units_for(old)
    has_systemd = Path("/run/systemd/system").is_dir()
    active_watchers = [w for w in watchers if has_systemd and systemd_active(w)]
    own_job = own_native_job(unit) if from_native_updater else None
    other_jobs = [j for j in jobs if j != own_job]
    require(not any(has_systemd and systemd_active(j) for j in other_jobs), "An existing updater job is active")
    # The retired updater may have left a queued request or preflight status
    # even though no service is executing it. Cancel only after the watchers
    # are stopped and the original request is safely in the recovery archive.
    status = old / "data/update-status.json"
    if status.exists():
        check_regular(status)
    for name in ("host-update-request.json", "embedded-update-request.json"):
        queued = old / "data" / name
        if queued.exists():
            check_regular(queued)
    recovery = Path("/root") / ("npm-improved-transition-" + time.strftime("%Y%m%d-%H%M%S") + "-" + str(os.getpid()) + ".tar")
    original_mode = stat.S_IMODE(old.stat().st_mode)
    original_uid, original_gid = old.stat().st_uid, old.stat().st_gid
    old_name = c["Name"].lstrip("/")
    running = [c["Id"]] + [x["Id"] for x in firewalls + databases if x["State"]["Running"]]
    stopped = []
    replacement_db = None
    renamed_db = False
    failed = None
    changed = renamed = committed = False
    try:
        if active_watchers:
            run("systemctl", "stop", *active_watchers)
        require(not any(has_systemd and systemd_active(j) for j in other_jobs), "An updater job began during preflight")
        for cid in running:
            run("docker", "stop", "-t", "30", cid, timeout=90)
            stopped.append(cid)
        if dbfile is not None:
            before = identity(old, dbfile)
        run("tar", "--acls", "--xattrs", "--numeric-owner", "-cpf", recovery, "-C", old.parent, old.name, timeout=3600)
        run("tar", "-tf", recovery, capture=True, timeout=3600)
        print("Verified recovery archive:", recovery, flush=True)
        if old != ROOT:
            old.rename(ROOT)
        changed = True
        os.chown(ROOT, 0, 0)
        os.chmod(ROOT, 0o700)
        if before[1] is not None:
            checkpoint = ROOT / "data/npmx-update-identity-checkpoint.json"
            atomic(checkpoint, (json.dumps({"format": 1, "identity": before[1],
                "secret_digest": before[2], "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}) + "\n").encode())
            owner = (ROOT / "data").stat()
            os.chown(checkpoint, owner.st_uid, owner.st_gid)
        for name in ("host-update-request.json", "embedded-update-request.json"):
            (ROOT / "data" / name).unlink(missing_ok=True)
        for request in (ROOT / "data").glob(".host-update-processing-*.json"):
            check_regular(request)
            request.unlink()
        # Old updater history cannot be used as an embedded rollback target.
        atomic(ROOT / "data/update-status.json", (json.dumps({"state": "idle", "message": "Legacy updater retired by " + VERSION + " transition."}) + "\n").encode())
        owner = (ROOT / "data").stat()
        os.chown(ROOT / "data/update-status.json", owner.st_uid, owner.st_gid)
        atomic(ROOT / "compose.yaml", (json.dumps(candidate, indent=2) + "\n").encode())
        atomic(ROOT / ".env", candidate_env((ROOT / ".env").read_text(), image).encode())
        preview = model(ROOT, NAME, [ROOT / "compose.yaml"], ROOT / ".env")
        require(set(preview["services"]) == ({"app", "db"} if db_container else {"app"}),
                "Candidate application/database services differ from the original deployment")
        app = preview["services"]["app"]
        require(app["network_mode"] == "host" and app["container_name"] == NAME and not app.get("ports"),
                "Candidate networking differs from contract")
        require(app["image"] == image, "Candidate image changed")
        for target, source in expected_mounts.items():
            if target in ("/var/run/docker.sock", "/run/npm-improved/project"):
                continue
            require(any(v["target"] == target and v["source"] == replace_root(source, old)
                        for v in app["volumes"]), "Persistent mount changed: " + target)
        a = environment(resolved["services"]["app"])
        b = environment(app)
        intentional_db_env = set()
        if bundled and db["host"] == "db":
            prefix = "DB_MYSQL_" if db["engine"] == "mysql" else "DB_POSTGRES_"
            intentional_db_env = {prefix + "HOST", prefix + "PORT"}
            require(b.get(prefix + "HOST") == "127.0.0.1", "Bundled database must bind on loopback")
        ignored = INTERNAL_ENV | intentional_db_env
        require({k: replace_root(v, old) for k, v in a.items() if k not in ignored} ==
                {k: v for k, v in b.items() if k not in ignored}, "Unrelated environment changed")
        if db_container:
            db_candidate = preview["services"]["db"]
            if db_container["Name"].lstrip("/") == NAME + "-db":
                run("docker", "rename", db_container["Id"], NAME + "-db-legacy-" + db_container["Id"][:12])
                renamed_db = True
            replacement_db = create_database_candidate(db_container, db_candidate, token)
            run("docker", "start", replacement_db)
            wait_database(replacement_db)
        payload = create_payload(c, old_image, new_image, app, old, token)
        marker = {"id": token}
        if dbfile is None and not bundled:
            marker.update(database_engine=db["engine"], source_schema=db["schema"],
                          source_connection=db["connection"])
        atomic(ROOT / ".npmi-legacy-transition.json", json.dumps(marker).encode())
        if old_name == NAME:
            run("docker", "rename", c["Id"], NAME + "-legacy-" + c["Id"][:12])
            renamed = True
        # A direct Docker Engine create avoids Compose deleting the old
        # container merely because its project/service labels are identical.
        created = engine("POST", "/containers/create?name=" + NAME, payload)
        new_id = created["Id"]
        require(re.fullmatch(r"[a-f0-9]{64}", new_id), "Invalid replacement identity")
        run("docker", "start", new_id)
        new = inspect(NAME)
        require(new["Id"] != c["Id"] and labels(new).get(LABEL) == "self-contained-host", "Wrong replacement container")
        health(new["Id"], VERSION, embedded=True)
        if dbfile is not None:
            verify_identity(before, identity(ROOT, dbfile))
        else:
            after = probe_database(new["Id"])
            require(after["engine"] == db["engine"] and after["schema"] == db["schema"],
                    "Database engine or migration source changed")
            if bundled:
                require(after["name"] == db["name"] and after["user"] == db["user"] and
                        after["host"] in ("127.0.0.1", "localhost"), "Bundled database connection changed unexpectedly")
            else:
                require(after["connection"] == db["connection"], "External database connection changed")
            verify_identity(before, external_identity(ROOT, after))
        require(not (ROOT / "data/npmx-update-identity-checkpoint.json").exists(), "NPMX identity checkpoint not reconciled")
        # The candidate cannot accept mutation APIs before this point. Enable
        # automatic restarts and publish the commit before releasing it.
        if replacement_db:
            engine("POST", "/containers/" + replacement_db + "/update", {"RestartPolicy": db_container["HostConfig"].get("RestartPolicy") or {"Name": "unless-stopped"}})
        policy = c["HostConfig"].get("RestartPolicy") or {"Name": "unless-stopped"}
        engine("POST", "/containers/" + new["Id"] + "/update", {"RestartPolicy": policy})
        (ROOT / ".npmi-legacy-transition.json").unlink()
        committed = True
        for name in (".npmi-legacy-database.snapshot", ".npmi-legacy-database-restored"):
            (ROOT / name).unlink(missing_ok=True)
        run("docker", "exec", new["Id"], "touch", "/run/npm-improved/activation-ready")
        run("docker", "rm", c["Id"], *(x["Id"] for x in others))
        if has_systemd:
            run("systemctl", "disable", "--now", *watchers, check=False)
            for name in watchers + jobs:
                (Path("/etc/systemd/system") / name).unlink(missing_ok=True)
            run("systemctl", "daemon-reload")
            require(not any(systemd_active(w) for w in watchers + other_jobs),
                    "Legacy host updater still active; cleanup not complete")
        binroot = Path("/usr/local/libexec/npm-improved") / unit.rsplit("-", 1)[1]
        if binroot.is_dir() and not binroot.is_symlink():
            for file in ("update-handoff.sh", "host-update-dispatch.py", "host-update-maintenance.py", "compose.firewall.yaml"):
                (binroot / file).unlink(missing_ok=True)
            if not any(binroot.iterdir()):
                binroot.rmdir()
        for file in ("host-updater-ready.json", "host-updater-maintenance.json"):
            (ROOT / "data" / file).unlink(missing_ok=True)
        for file in files:
            if file.name == "compose.firewall.yaml" and file.parent == old:
                (ROOT / file.name).unlink(missing_ok=True)
        if old != ROOT and old.parent == Path("/opt/npm-improved-migration"):
            try: old.parent.rmdir()
            except OSError: pass  # Never remove unrelated files.
        print("Transition complete: one NPMi application container; existing optional database preserved. Recovery archive:", recovery)
    except BaseException:
        if not committed:
            print("Restoring the original application", file=sys.stderr, flush=True)
            replacement = find_candidate(token)
            if replacement:
                require(replacement not in ids, "Refusing to remove the original application")
                # If the candidate captured an external DB, it may have
                # performed startup writes. Restart only that same candidate
                # in recovery-only mode before restoring the filesystem.
                snapshot = ROOT / ".npmi-legacy-database.snapshot"
                if dbfile is None and not bundled and snapshot.exists():
                    check_regular(snapshot)
                    run("docker", "stop", "-t", "30", replacement, timeout=90, check=False)
                    require(not inspect(replacement)["State"]["Running"], "Candidate must be stopped before database recovery")
                    marker["restore"] = True
                    atomic(ROOT / ".npmi-legacy-transition.json", json.dumps(marker).encode())
                    run("docker", "start", replacement)
                    restored = ROOT / ".npmi-legacy-database-restored"
                    deadline = time.monotonic() + 1800
                    while time.monotonic() < deadline:
                        if restored.is_file() and restored.read_text().strip() == token:
                            break
                        if not inspect(replacement)["State"]["Running"]:
                            require(restored.is_file() and restored.read_text().strip() == token,
                                    "External database recovery failed; original archive and candidate retained")
                            break
                        time.sleep(2)
                    require(restored.is_file() and restored.read_text().strip() == token,
                            "External database recovery timed out; original archive and candidate retained")
                run("docker", "rm", "-f", replacement)
            if db_container:
                # Find a database candidate even when create succeeded but its
                # response was lost. Never remove the original DB container.
                candidate_db = find_candidate(token + "-db")
                if candidate_db:
                    require(candidate_db not in ids, "Refusing to remove original database container")
                    run("docker", "rm", "-f", candidate_db)
                if renamed_db:
                    run("docker", "rename", db_container["Id"], db_container["Name"].lstrip("/"))
            if changed:
                # Retain the failed replacement in a private temporary path.
                # Never delete data before the original archive is restored.
                failed = ROOT.with_name(".npmi-failed-" + str(os.getpid()))
                ROOT.rename(failed)
                run("tar", "--acls", "--xattrs", "--numeric-owner", "-xpf", recovery,
                    "-C", old.parent, timeout=3600)
                os.chown(old, original_uid, original_gid)
                os.chmod(old, original_mode)
                print("Failed replacement retained at:", failed, file=sys.stderr)
            if renamed:
                run("docker", "rename", c["Id"], old_name)
            for cid in reversed(stopped):
                run("docker", "start", cid)
                if db_container and cid == db_container["Id"]:
                    wait_database(cid)
            if active_watchers:
                run("systemctl", "start", *active_watchers)
            health(c["Id"])
            # The original is healthy and the retained archive is intact.
            # A successful rollback must not leave a migration tree behind.
            if failed is not None:
                shutil.rmtree(failed)
        else:
            print("Replacement is healthy; legacy cleanup requires completion.", file=sys.stderr)
        raise

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--container", help="Existing NPMi container name or ID")
    parser.add_argument("--from-native-updater", action="store_true")
    parser.add_argument("--target-version", default=VERSION)
    args = parser.parse_args()
    require(args.target_version == VERSION, "Transition utility does not match the requested release")
    lock = os.open("/run/lock/npm-improved-transition.lock", os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        migrate(args.container, from_native_updater=args.from_native_updater)
    finally:
        os.close(lock)

if __name__ == "__main__":
    main()
