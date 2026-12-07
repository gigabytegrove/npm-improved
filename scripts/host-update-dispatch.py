#!/usr/bin/env python3
"""systemd-launched, root-owned in-place updater. Creates NO containers."""
import fcntl
import datetime
import hashlib
from urllib.request import Request, urlopen
import copy
import socket
import tempfile
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys

# The native updater owns this file and the existing project. This conversion
# does not move the project, its mounts, database or NPMX state.
def atomic_bytes(path, contents, mode=0o600):
    with tempfile.NamedTemporaryFile(dir=path.parent, prefix=".npmi-compose-", delete=False) as handle:
        temp = Path(handle.name)
        try:
            os.fchmod(handle.fileno(), mode)
            handle.write(contents)
            handle.flush()
            os.fsync(handle.fileno())
        except BaseException:
            temp.unlink(missing_ok=True)
            raise
    try:
        os.replace(temp, path)
    finally:
        temp.unlink(missing_ok=True)


def compose_model(root, compose_file, raw=False):
    command = ["docker", "compose", "--project-directory", str(root), "-f",
               str(compose_file), "--env-file", str(root / ".env"),
               "config", "--format", "json"]
    if raw:
        command.extend(["--no-interpolate", "--no-normalize", "--no-path-resolution",
                        "--no-env-resolution"])
    return json.loads(subprocess.check_output(command, text=True, timeout=30))


def inspect_container(cid):
    return json.loads(subprocess.check_output(
        ["docker", "inspect", cid], text=True, timeout=20))[0]


def environment_dict(service):
    value = service.get("environment", {})
    if isinstance(value, dict):
        return dict(value)
    if isinstance(value, list):
        return dict((row.split("=", 1) if "=" in row else (row, None)) for row in value)
    raise ValueError("Unsupported Compose environment format")


def check_loopback_available(port):
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
        try:
            probe.bind(("127.0.0.1", port))
        except OSError as exc:
            raise ValueError(f"Host port {port} is already occupied; refusing network conversion") from exc


def mapped_port(published, target):
    matches = [row for row in published if int(row.get("target", 0)) == target
               and row.get("protocol", "tcp") == "tcp"]
    ports = {str(row.get("published", target)) for row in matches}
    if len(ports) > 1 or any(not value.isdecimal() for value in ports):
        raise ValueError(f"Ambiguous published mapping for port {target}")
    if any(row.get("host_ip", "") not in ("", "0.0.0.0", "::") for row in matches):
        raise ValueError("A restricted host binding cannot silently be expanded to all interfaces")
    return int(next(iter(ports))) if ports else target


def prepare_host_compose(root, compose_file, old_cid, previous_image):
    root = Path(root).resolve()
    compose_file = Path(compose_file)
    if compose_file.parent.resolve() != root or compose_file.is_symlink():
        raise ValueError("Unsupported Compose project path")
    original = compose_file.read_bytes()
    if len(original) > 1024 * 1024:
        raise ValueError("Compose file exceeds conversion size limit")
    old = compose_model(root, compose_file)
    raw = compose_model(root, compose_file, raw=True)
    if old.get("name") != raw.get("name"):
        raise ValueError("Compose project identity changed during configuration rendering")
    services = old["services"]
    raw_services = raw["services"]
    actual = inspect_container(old_cid)
    project = actual["Config"]["Labels"].get("com.docker.compose.project")
    if project != old.get("name") or actual["Config"]["Labels"].get("com.docker.compose.service") != "app":
        raise ValueError("Running app does not belong to the existing Compose project")
    old_app = services["app"]
    app = raw_services["app"]
    if not isinstance(app.get("image"), str) or "NPM_IMAGE" not in app["image"]:
        raise ValueError("Existing Compose must reference NPM_IMAGE to support safe in-place updates")
    old_env = environment_dict(old_app)
    new_env = environment_dict(app)
    actual_mode = actual["HostConfig"]["NetworkMode"]
    old_host = actual_mode == "host"
    if old_host != (old_app.get("network_mode") == "host"):
        raise ValueError("Current container networking differs from its Compose configuration")
    if old_app.get("network_mode") not in (None, "", "bridge", "host"):
        raise ValueError("Unsupported current app network mode")
    old_networks = old_app.get("networks", {}) or {}
    if set(old_networks) - {"default"}:
        raise ValueError("Custom Docker networks require explicit host-network endpoint conversion")
    old_admin = int(old_env.get("NPM_ADMIN_PORT", "81"))
    published = old_app.get("ports", [])
    admin = old_admin if old_host else mapped_port(published, old_admin)
    if not old_host:
        for row in published:
            target = int(row["target"])
            protocol = row.get("protocol", "tcp")
            value = str(row.get("published", target))
            if not value.isdecimal() or row.get("host_ip", "") not in ("", "0.0.0.0", "::"):
                raise ValueError("Nonstandard port binding cannot be safely converted")
            if target != old_admin or protocol != "tcp":
                if int(value) != target:
                    raise ValueError("Host networking cannot preserve remapped HTTP, HTTPS or stream ports")
        check_loopback_available(3000)
    if admin in (80, 443, 3000) or not 1 <= admin <= 65535:
        raise ValueError("Management port conflicts with a reserved NPMi port")

    # Keep the same source volumes, environment variables and service name.
    # Compose itself parses both old and candidate configuration. No YAML
    # indentation guesses and no rewriting of application data.
    app.pop("ports", None)
    app.pop("networks", None)
    app["network_mode"] = "host"
    app["cap_add"] = list(dict.fromkeys([*(app.get("cap_add") or []), "NET_ADMIN"]))
    new_env.update(NPM_ADMIN_PORT=str(admin), NPM_DOCKER_NETWORK_MODE="host")
    app["environment"] = new_env

    # The optional existing database service is not replaced by a new database.
    # If it was reachable only by Compose DNS, expose the same service locally.
    db_changed = False
    db_env_keys = set()
    for prefix, native_port in (("DB_MYSQL", 3306), ("DB_POSTGRES", 5432)):
        host_key, port_key = prefix + "_HOST", prefix + "_PORT"
        if old_env.get(host_key) != "db":
            continue
        if "db" not in services:
            raise ValueError("Configured database service is missing")
        db = services["db"]
        raw_db = raw_services["db"]
        db_ids = subprocess.check_output(
            ["docker", "compose", "--project-directory", str(root), "-f",
             str(compose_file), "--env-file", str(root / ".env"), "ps", "-q", "db"],
            text=True, timeout=20).splitlines()
        if len(db_ids) != 1:
            raise ValueError("Existing database service is not uniquely running")
        db_actual = inspect_container(db_ids[0])
        if not db_actual["State"]["Running"]:
            raise ValueError("Existing database service is not running")
        data_target = "/var/lib/mysql" if native_port == 3306 else "/var/lib/postgresql/data"
        mounts = [m for m in db_actual["Mounts"] if m["Destination"] == data_target]
        expected = [m for m in db.get("volumes", []) if m.get("target") == data_target]
        if len(mounts) != 1 or len(expected) != 1 or expected[0].get("type") != "bind":
            raise ValueError("Database persistence must be a verified existing bind mount")
        if Path(mounts[0]["Source"]).resolve() != Path(expected[0]["source"]).resolve():
            raise ValueError("Existing database mount differs from Compose")
        db_port = int(old_env.get(port_key, native_port))
        candidates = [p for p in db.get("ports", []) if int(p.get("target", 0)) == db_port
                      and p.get("protocol", "tcp") == "tcp"
                      and p.get("host_ip", "") in ("", "0.0.0.0", "127.0.0.1")]
        if len(candidates) > 1:
            raise ValueError("Ambiguous database host port mapping")
        if candidates:
            host_port = int(candidates[0]["published"])
        else:
            host_port = db_port
            check_loopback_available(host_port)
            raw_db["ports"] = [*(raw_db.get("ports") or []), f"127.0.0.1:{host_port}:{db_port}"]
            db_changed = True
        new_env[host_key] = "127.0.0.1"
        new_env[port_key] = str(host_port)
        db_env_keys.update((host_key, port_key))

    raw_services.pop("firewall", None)
    for name, service in raw_services.items():
        deps = service.get("depends_on", {})
        if "firewall" in deps:
            if name != "app":
                raise ValueError("Unrelated service depends on the legacy firewall container")
            if isinstance(deps, dict):
                deps.pop("firewall")
            else:
                service["depends_on"] = [dep for dep in deps if dep != "firewall"]

    # Never touch a container outside this exact project and service.
    fw_ids = subprocess.check_output(
        ["docker", "ps", "-aq", "--filter", "label=com.docker.compose.project=" + project,
         "--filter", "label=com.docker.compose.service=firewall"], text=True, timeout=20).splitlines()
    if len(fw_ids) > 1:
        raise ValueError("More than one legacy firewall container found")
    firewall = fw_ids[0] if fw_ids else ""
    fw_running = bool(firewall and inspect_container(firewall)["State"]["Running"])

    with tempfile.NamedTemporaryFile(dir=root, prefix=".npmi-compose-", suffix=".yaml", delete=False) as handle:
        candidate = Path(handle.name)
    try:
        atomic_bytes(candidate, (json.dumps(raw, indent=2) + "\n").encode())
        new = compose_model(root, candidate)
        if old["name"] != new["name"] or set(new["services"]) != set(services) - {"firewall"}:
            raise ValueError("Conversion would change the project or unrelated services")
        new_app = new["services"]["app"]
        if new_app.get("network_mode") != "host" or new_app.get("ports") or "NET_ADMIN" not in new_app.get("cap_add", []):
            raise ValueError("Candidate is not a host-networked integrated firewall deployment")
        if new_app.get("volumes") != old_app.get("volumes"):
            raise ValueError("Conversion would change the existing persistent mounts")
        changed_env = {"NPM_ADMIN_PORT", "NPM_DOCKER_NETWORK_MODE"} | db_env_keys
        if {k: v for k, v in environment_dict(new_app).items() if k not in changed_env} != {
                k: v for k, v in old_env.items() if k not in changed_env}:
            raise ValueError("Conversion would change unrelated environment settings")
        ignored = {"environment", "ports", "networks", "network_mode", "cap_add", "depends_on"}
        if {k: v for k, v in new_app.items() if k not in ignored} != {k: v for k, v in old_app.items() if k not in ignored}:
            raise ValueError("Conversion would change unrelated application settings")
        for name in set(new["services"]) - {"app"}:
            a, b = copy.deepcopy(services[name]), copy.deepcopy(new["services"][name])
            if name == "db" and db_changed:
                a.pop("ports", None)
                b.pop("ports", None)
            if a != b:
                raise ValueError("Conversion would change unrelated service " + name)
        backup = compose_file.with_name(compose_file.name + ".npm-update-previous.json")
        state = {"compose": original.decode("utf-8"), "mode": compose_file.stat().st_mode & 0o777,
                 "previous_image": previous_image, "firewall": firewall,
                 "firewall_running": fw_running, "old_host": old_host, "db_changed": db_changed}
        atomic_bytes(backup, (json.dumps(state) + "\n").encode())
        os.replace(candidate, compose_file)
    finally:
        candidate.unlink(missing_ok=True)
    print("|".join((firewall, "1" if fw_running else "0", "1" if old_host else "0",
                    "1" if db_changed else "0")))


def restore_host_compose(compose_file, expected_image):
    compose_file = Path(compose_file)
    backup = compose_file.with_name(compose_file.name + ".npm-update-previous.json")
    if backup.is_symlink() or not backup.is_file():
        raise ValueError("Original Compose rollback backup is unavailable")
    state = json.loads(backup.read_text())
    if state["previous_image"] != expected_image:
        raise ValueError("Compose rollback backup does not match the previous image")
    atomic_bytes(compose_file, state["compose"].encode(), int(state["mode"]))
    print("|".join((state["firewall"], "1" if state["firewall_running"] else "0",
                    "1" if state["old_host"] else "0", "1" if state["db_changed"] else "0")))


def transition_asset(release, tag, image):
    if release.get("tag_name") != tag or release.get("draft") or bool(release.get("prerelease")) != ("-" in tag):
        raise ValueError("Target release is not published on the requested channel")
    revision = release.get("target_commitish", "")
    if not re.fullmatch(r"[a-f0-9]{40}", revision):
        raise ValueError("Target release lacks an immutable source revision")
    labels = image["Config"].get("Labels") or {}
    if (labels.get("io.gigabytegrove.npmi.deployment") != "self-contained-host"
            or labels.get("org.opencontainers.image.revision") != revision
            or labels.get("org.opencontainers.image.version", "").lstrip("v") != tag.lstrip("v")
            or not 0 < len(image["RootFS"]["Layers"]) <= 100):
        raise ValueError("Target image does not match the embedded release contract")
    name = f"npm-improved-{tag}-transition.py"
    assets = [a for a in release.get("assets", []) if a.get("name") == name]
    if len(assets) != 1:
        raise ValueError("Target release has no verified updater transition asset")
    asset = assets[0]
    if not re.fullmatch(r"sha256:[a-f0-9]{64}", asset.get("digest") or "") or not 0 < asset.get("size", 0) <= 1024 * 1024:
        raise ValueError("Target transition has no bounded published digest")
    return asset


def transition_embedded(root, target, tag):
    root = Path(root).resolve()
    try:
        if os.geteuid() != 0 or not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc)\.[0-9]+)?", tag) or target != "ghcr.io/gigabytegrove/npm-improved:" + tag:
            raise ValueError("Invalid embedded transition request")
        ids = subprocess.check_output(["docker", "ps", "-q", "--no-trunc",
            "--filter", "label=com.docker.compose.service=app",
            "--filter", "label=com.docker.compose.project.working_dir=" + str(root)],
            text=True, timeout=20).splitlines()
        if len(ids) != 1:
            raise ValueError("Cannot identify exactly one existing application for this project")
        image = json.loads(subprocess.check_output(["docker", "image", "inspect", target], text=True, timeout=20))[0]
        request = Request("https://api.github.com/repos/gigabytegrove/npm-improved/releases/tags/" + tag,
                          headers={"User-Agent": "NPMi-native-updater", "Accept": "application/vnd.github+json"})
        with urlopen(request, timeout=30) as response:
            release = json.loads(response.read(2 * 1024 * 1024))
        asset = transition_asset(release, tag, image)
        url = "https://github.com/gigabytegrove/npm-improved/releases/download/" + tag + "/" + asset["name"]
        with urlopen(Request(url, headers={"User-Agent": "NPMi-native-updater"}), timeout=60) as response:
            data = response.read(1024 * 1024 + 1)
        if len(data) != asset["size"] or "sha256:" + hashlib.sha256(data).hexdigest() != asset["digest"]:
            raise ValueError("Embedded transition asset checksum mismatch")
        with tempfile.TemporaryDirectory(prefix="npmi-verified-transition-") as tmp:
            script = Path(tmp) / "transition.py"
            script.write_bytes(data)
            script.chmod(0o700)
            subprocess.run([sys.executable, str(script), "--container", ids[0],
                            "--from-native-updater", "--target-version", tag], check=True, cwd="/")
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        # Never recreate a relocated legacy directory after a committed
        # transition. The migration itself reports any post-commit failure.
        status_path = root / "data/update-status.json"
        if status_path.parent.is_dir() and (root / "data/host-updater-ready.json").is_file():
            try:
                status = json.loads(status_path.read_text())
            except (OSError, ValueError):
                status = {}
            status.update(state="failed", message="Embedded transition did not complete.", error=str(error))
            owner = status_path.stat() if status_path.exists() else status_path.parent.stat()
            atomic_bytes(status_path, (json.dumps(status) + "\n").encode())
            os.chown(status_path, owner.st_uid, owner.st_gid)
        raise SystemExit(str(error))


def normalize_app_name(root, version):
    # Run only after the already-authorized updater has installed and verified
    # this exact application version. No container stop, recreate, or move.
    root = Path(root).resolve()
    ids = subprocess.check_output(["docker", "ps", "-q", "--no-trunc",
        "--filter", "label=com.docker.compose.service=app",
        "--filter", "label=com.docker.compose.project.working_dir=" + str(root)],
        text=True, timeout=15).splitlines()
    if len(ids) != 1:
        raise ValueError("Cannot identify exactly one running NPMi app for naming")
    cid = ids[0]
    actual = inspect_container(cid)
    labels = actual["Config"]["Labels"]
    environment = dict(entry.split("=", 1) for entry in actual["Config"].get("Env", []) if "=" in entry)
    if (labels.get("org.opencontainers.image.version", "").lstrip("v") != version.lstrip("v")
            or environment.get("NPM_BUILD_VERSION", "").lstrip("v") != version.lstrip("v")):
        raise ValueError("Running NPMi image version does not match the verified updater")
    if actual.get("State", {}).get("Health", {}).get("Status") != "healthy":
        raise ValueError("NPMi must be healthy before normalizing its name")
    config_files = labels.get("com.docker.compose.project.config_files", "").split(",")
    if len(config_files) != 1:
        raise ValueError("Multiple Compose files require preserving the existing name")
    file = Path(config_files[0])
    if file.parent.resolve() != root or file.is_symlink() or not file.is_file():
        raise ValueError("Unsafe Compose file for naming")
    original = file.read_bytes()
    mode = file.stat().st_mode & 0o777
    old = compose_model(root, file)
    if old.get("name") != labels.get("com.docker.compose.project"):
        raise ValueError("Compose identity mismatch")
    if actual["Name"] == "/npm-improved" and old["services"]["app"].get("container_name") == "npm-improved":
        return
    conflicts = subprocess.check_output(["docker", "ps", "-aq", "--no-trunc",
        "--filter", "name=^/npm-improved$"], text=True, timeout=15).splitlines()
    if any(other != cid for other in conflicts):
        raise ValueError("Canonical container name is already occupied; no container was removed")
    raw = compose_model(root, file, raw=True)
    raw["services"]["app"]["container_name"] = "npm-improved"
    expected = copy.deepcopy(old)
    expected["services"]["app"]["container_name"] = "npm-improved"
    with tempfile.NamedTemporaryFile(dir=root, prefix=".npmi-name-", suffix=".yaml", delete=False) as handle:
        candidate = Path(handle.name)
    try:
        atomic_bytes(candidate, (json.dumps(raw, indent=2) + "\n").encode(), mode)
        if compose_model(root, candidate) != expected:
            raise ValueError("Naming change would alter unrelated Compose settings")
        os.replace(candidate, file)
        try:
            if actual["Name"] != "/npm-improved":
                subprocess.run(["docker", "rename", cid, "npm-improved"], check=True, timeout=15)
        except BaseException:
            if inspect_container(cid)["Name"] != "/npm-improved":
                atomic_bytes(file, original, mode)
                raise
        print("NPMi canonical container name verified; project and mounts unchanged")
    finally:
        candidate.unlink(missing_ok=True)


def reconcile_completed_update_name(root, version):
    """Bridge the old dispatcher's completed transaction into the new installer.

    A package refresh alone is not permission to rename a running deployment.
    The legacy handoff must have recorded a completed update to this exact
    version, and normalize_app_name must independently verify the running
    image identity, health, Compose identity and absence of a name conflict.
    """
    root = Path(root).resolve()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc)\.[0-9]+)?", version):
        raise ValueError("Invalid verified updater version")
    path = root / "data" / "update-status.json"
    try:
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 65536:
            return False
        status = json.loads(path.read_text(encoding="utf-8"))
        if (not isinstance(status, dict) or status.get("state") != "completed"
                or status.get("action") != "update"
                or str(status.get("target_version", "")).lstrip("v") != version):
            return False
        normalize_app_name(root, version)
        return True
    except (ValueError, TypeError, KeyError, OSError, subprocess.SubprocessError) as error:
        # Preserve a healthy application and finish native program readiness.
        # A shared host may legitimately have an occupied canonical name.
        print("Container-name reconciliation deferred: " + str(error), file=sys.stderr)
        return False


ACTIVE_STATES = {"preflight", "pulling", "staging", "restarting", "verifying", "rolling_back"}


def recover_abandoned(root):
    """Reconcile only an idle native executor with a proven live deployment.

    Never start/recreate a container or restore an environment from this timer.
    An ambiguous or partially converted deployment remains blocked for review.
    """
    root = Path(root).resolve()
    data = root / "data"
    if data.is_symlink() or not data.is_dir() or data.stat().st_mode & stat.S_IWOTH:
        raise ValueError("Unsafe native updater data directory")
    ready = data / "host-updater-ready.json"
    if ready.is_symlink() or not ready.is_file():
        return False
    marker = json.loads(ready.read_text())
    if marker.get("mode") != "native-host-service" or marker.get("project_dir") != str(root):
        return False
    unit = "npm-improved-update-" + hashlib.sha256(str(root).encode()).hexdigest()[:12] + ".service"
    if subprocess.check_output(["systemctl", "show", unit, "-p", "ActiveState", "--value"],
                               text=True, timeout=10).strip() not in {"inactive", "failed"}:
        return False
    fd = os.open(data / ".host-update.lock",
                 os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW | os.O_NONBLOCK, 0o600)
    with os.fdopen(fd, "a+") as lock:
        if not stat.S_ISREG(os.fstat(lock.fileno()).st_mode):
            raise ValueError("Unsafe native updater lock")
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return False
        for name in ("host-update-request.json", "embedded-update-request.json"):
            p = data / name
            if p.exists() or p.is_symlink():
                return False
        path = data / "update-status.json"
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 65536:
            return False
        raw = path.read_bytes()
        status = json.loads(raw)
        if status.get("state") not in ACTIVE_STATES:
            return False
        now = datetime.datetime.now(datetime.timezone.utc)
        started = datetime.datetime.fromisoformat(status["started_at"].replace("Z", "+00:00"))
        if started.tzinfo is None or (now - started).total_seconds() < 900:
            return False
        ids = subprocess.check_output(["docker", "ps", "-q", "--no-trunc",
            "--filter", "label=com.docker.compose.service=app",
            "--filter", "label=com.docker.compose.project.working_dir=" + str(root)],
            text=True, timeout=15).splitlines()
        if len(ids) != 1:
            return False
        cid = ids[0]
        app = inspect_container(cid)
        if app["State"].get("Health", {}).get("Status") != "healthy":
            return False
        labels = app["Config"]["Labels"]
        files = labels.get("com.docker.compose.project.config_files", "").split(",")
        if len(files) != 1:
            return False
        compose_file = Path(files[0])
        if compose_file.parent.resolve() != root or compose_file.is_symlink():
            return False
        model = compose_model(root, compose_file)
        if model.get("name") != labels.get("com.docker.compose.project"):
            return False
        service = model["services"]["app"]
        if service.get("image") != app["Config"]["Image"]:
            return False
        if (service.get("network_mode") == "host") != (app["HostConfig"]["NetworkMode"] == "host"):
            return False
        mounts = {m["Destination"]: Path(m["Source"]).resolve() for m in app["Mounts"]}
        if mounts.get("/data") != data or mounts.get("/etc/letsencrypt") != root / "letsencrypt":
            return False
        env = dict(v.split("=", 1) for v in app["Config"]["Env"] if "=" in v)
        version = env.get("NPM_BUILD_VERSION", "").lstrip("v")
        allowed = {str(status.get(key, "")).lstrip("v") for key in
                   ("source_version", "previous_version", "target_version")}
        if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc)\.[0-9]+)?", version) or version not in allowed:
            return False
        if labels.get("org.opencontainers.image.version", "").lstrip("v") != version:
            return False
        health = subprocess.check_output(["docker", "exec", cid, "sh", "-ec",
            'curl -fsS --max-time 10 "http://127.0.0.1:${NPM_ADMIN_PORT:-81}/__npm_improved/health"'],
            text=True, timeout=15)
        if json.loads(health).get("status") not in {"ok", "degraded"}:
            return False
        if path.read_bytes() != raw:
            return False
        metadata = path.stat()
        # Keep a private original receipt in the root-owned native program directory.
        receipt = Path(__file__).resolve().parent / ("abandoned-" + hashlib.sha256(raw).hexdigest() + ".json")
        atomic_bytes(receipt, raw)
        status.update(state="failed", completed_at=now.isoformat(),
                      message="An interrupted native update was reconciled. The running application was verified; a new update may be requested.")
        with tempfile.NamedTemporaryFile(dir=data, prefix=".reconciled-", delete=False) as out:
            temp = Path(out.name)
            try:
                os.fchown(out.fileno(), metadata.st_uid, metadata.st_gid)
                os.fchmod(out.fileno(), stat.S_IMODE(metadata.st_mode))
                out.write((json.dumps(status, indent=2) + "\n").encode())
                out.flush()
                os.fsync(out.fileno())
                os.replace(temp, path)
            finally:
                temp.unlink(missing_ok=True)
        return True


def main():
    if len(sys.argv) != 2:
        raise SystemExit("Project path required")
    root = Path(sys.argv[1]).resolve()
    if not root.is_absolute() or not (root / ".env").is_file():
        raise SystemExit("Invalid NPMi project directory")
    data = root / "data"
    if data.is_symlink() or not data.is_dir():
        raise SystemExit("Invalid native updater data directory")
    if data.stat().st_mode & stat.S_IWOTH:
        raise SystemExit("Native updater data directory is world-writable")
    queue = data / "host-update-request.json"
    script = Path(__file__).resolve().with_name("update-handoff.sh")
    maintenance = script.with_name("host-update-maintenance.py")
    if not script.is_file() or not os.access(script, os.X_OK):
        raise SystemExit("Native update runner not installed")
    with (data / ".host-update.lock").open("a+") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return
        if queue.is_symlink() or not queue.is_file():
            return
        processing = data / (".host-update-processing-" + str(os.getpid()) + ".json")
        queue.replace(processing)
        try:
            file_flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
            fd = os.open(processing, file_flags)
            with os.fdopen(fd, "r", encoding="utf-8") as request_file:
                metadata = os.fstat(request_file.fileno())
                if not stat.S_ISREG(metadata.st_mode) or metadata.st_size > 16384:
                    raise ValueError("Native updater request must be a bounded regular file")
                raw = request_file.read(16385)
                if len(raw) > 16384:
                    raise ValueError("Native updater request exceeds its size limit")
                request = json.loads(raw)
            if not isinstance(request, dict):
                raise ValueError("Invalid request")
            action = request.get("action")
            mode = request.get("mode")
            source = request.get("source_version")
            version = request.get("target_version")
            target = request.get("target_image", "")
            initiator = str(request.get("initiated_by", ""))
            reinstall = request.get("reinstall", False)
            if not isinstance(reinstall, bool) or (reinstall and action != "update"):
                raise ValueError("Invalid reinstall request")
            release_image = r"ghcr\.io/gigabytegrove/npm-improved:v[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc)\.[0-9]+)?"
            if action not in {"update", "restart", "rollback"}:
                raise ValueError("Unsupported operation")
            if mode not in {"sqlite", "mysql", "postgres"}:
                raise ValueError("Invalid database mode")
            if request.get("project_dir") != str(root):
                raise ValueError("Project mismatch")
            if not re.fullmatch(r"[0-9]{1,12}", initiator):
                raise ValueError("Invalid administrator identity")
            if not isinstance(source, str) or not re.fullmatch(r"[A-Za-z0-9._-]{1,40}", source):
                raise ValueError("Invalid source version")
            if not isinstance(version, str) or not re.fullmatch(
                r"(?:v?[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]{1,20})?|previous|unknown|local)", version
            ):
                raise ValueError("Invalid destination version")
            if not isinstance(target, str):
                raise ValueError("Invalid target image")
            if action == "update" and not re.fullmatch(release_image, target):
                raise ValueError("Only official NPMi release versions may be installed")
            if action == "update":
                release_channel = request.get("channel", "stable")
                if release_channel not in {"stable", "beta", "alpha"}:
                    raise ValueError("Unsupported update channel")
                suffix = target.rsplit(":", 1)[1]
                detected_channel = "beta" if "-beta." in suffix else (
                    "alpha" if "-alpha." in suffix or "-rc." in suffix else "stable"
                )
                if detected_channel != release_channel:
                    raise ValueError("The release tag does not match the selected channel")
                if release_channel != "stable":
                    ready_file = data / "host-updater-ready.json"
                    try:
                        ready = json.loads(ready_file.read_text(encoding="utf-8"))
                    except (OSError, ValueError):
                        ready = {}
                    if ready.get("mode") != "native-host-service" or ready.get("project_dir") != str(root) or int(ready.get("protocol", 0)) < 2:
                        raise ValueError("Prerelease updates require the verified protocol-2 host updater")
            if action == "update" and re.fullmatch(r"v?1\.8\.1(?:-(?:alpha|beta|rc)\.\d+)?", version):
                raise ValueError("NPMi v1.8.1 was withdrawn and cannot be installed")
            if action == "update" and target.rsplit(":", 1)[1] != "v" + version.lstrip("v"):
                raise ValueError("Requested image tag and version do not match")
            if action == "rollback" and target != "npm-improved:local" and not re.fullmatch(release_image, target):
                raise ValueError("Invalid rollback image")
            if action == "rollback" and target != "npm-improved:local" and target.rsplit(":", 1)[1] != "v" + version.lstrip("v"):
                raise ValueError("Rollback image tag and version do not match")
            if action == "restart" and target:
                raise ValueError("Restart may not replace the image")
            env = dict(os.environ,
                NPM_UPDATE_PROJECT_DIR=str(root),
                NPM_UPDATE_STATUS_FILE=str(data / "update-status.json"),
                NPM_UPDATE_INITIATED_BY=initiator,
                NPM_UPDATE_REINSTALL="1" if reinstall else "0",
            )
            result = subprocess.run(
                [str(script), action, target, mode, source, version],
                cwd=root, env=env, check=False,
            )
            if result.returncode:
                raise SystemExit(result.returncode)

            # A committed embedded transition has retired the native marker.
            # Do not reinstall native services after that transaction.
            if not (data / "host-updater-ready.json").is_file():
                return

            # Application replacement is verified. Update the native host
            # programs from the *published* matching release in-place.
            # An unreachable GitHub release must never undo a healthy app.
            # The host's periodic maintenance timer retries failed refreshes.
            app_release = version if action == "update" else source
            if action == "update":
                try:
                    normalize_app_name(root, version)
                except (ValueError, OSError, subprocess.SubprocessError) as error:
                    print("Healthy application retained; container-name normalization deferred: " + str(error), file=sys.stderr)
            if re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-(?:alpha|beta|rc)\.[0-9]+)?", app_release.lstrip("v")):
                try:
                    command = [str(maintenance), str(root), "--version", app_release.lstrip("v")]
                    if reinstall:
                        command.append("--force")
                    subprocess.run(command, check=True, timeout=110)
                except (OSError, subprocess.CalledProcessError, subprocess.TimeoutExpired) as error:
                    print("Native updater housekeeping will retry on the next scheduled maintenance run.", file=sys.stderr)
        except (ValueError, TypeError, OSError, json.JSONDecodeError) as error:
            status_path = data / "update-status.json"
            try:
                status = json.loads(status_path.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                status = {}
            status.update(state="failed", message="Native host updater rejected request.",
                          error=str(error))
            temp = data / (".host-update-status-" + str(os.getpid()))
            descriptor = os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(descriptor, "w", encoding="utf-8") as output:
                output.write(json.dumps(status, indent=2) + "\n")
            temp.replace(status_path)
            raise SystemExit(str(error))
        finally:
            processing.unlink(missing_ok=True)

if __name__ == "__main__":
    if len(sys.argv) == 4 and sys.argv[1] == "--normalize-app-name":
        normalize_app_name(*sys.argv[2:])
    elif len(sys.argv) == 4 and sys.argv[1] == "--reconcile-completed-update-name":
        reconcile_completed_update_name(*sys.argv[2:])
    elif len(sys.argv) == 3 and sys.argv[1] == "--recover-abandoned":
        recover_abandoned(sys.argv[2])
    elif len(sys.argv) == 5 and sys.argv[1] == "--transition-embedded":
        transition_embedded(*sys.argv[2:])
    elif len(sys.argv) == 6 and sys.argv[1] == "--prepare-host-compose":
        prepare_host_compose(*sys.argv[2:])
    elif len(sys.argv) == 4 and sys.argv[1] == "--restore-host-compose":
        restore_host_compose(*sys.argv[2:])
    else:
        main()
