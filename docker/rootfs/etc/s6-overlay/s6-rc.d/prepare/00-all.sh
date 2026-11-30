#!/command/with-contenv bash
# shellcheck shell=bash

set -e

. /usr/bin/common.sh

if [ "$(id -u)" != "0" ]; then
	log_fatal "This docker container must be run as root, do not specify a user.\nYou can specify PUID and PGID env vars to run processes as that user and group after initialization."
fi

if [ "$DEBUG" = "true" ]; then
	set -x
fi

. /etc/s6-overlay/s6-rc.d/prepare/60-secrets.sh
/command/with-contenv /usr/local/bin/npm-improved-updater --startup-gate

. /etc/s6-overlay/s6-rc.d/prepare/10-usergroup.sh
. /etc/s6-overlay/s6-rc.d/prepare/20-paths.sh
. /etc/s6-overlay/s6-rc.d/prepare/25-protection.sh
. /etc/s6-overlay/s6-rc.d/prepare/26-analytics.sh
. /etc/s6-overlay/s6-rc.d/prepare/30-ownership.sh

# Repair only the known generated legacy default-site stanza before NGINX
# begins serving traffic. Preserve all other directives and file ownership.
python3 - <<'PY'
import os
import re
from pathlib import Path
import stat
import tempfile
file = Path("/data/nginx/default_host/site.conf")
if file.is_file() and not file.is_symlink():
    original = file.read_bytes()
    old = b"    try_files $uri /index.html;"
    new = b"    try_files $uri /index.html =404;"
    if original.count(old) == 1:
        info = file.stat()
        fd, name = tempfile.mkstemp(prefix=".npmi-default-", dir=file.parent)
        try:
            with os.fdopen(fd, "wb") as output:
                os.fchmod(output.fileno(), stat.S_IMODE(info.st_mode))
                os.fchown(output.fileno(), info.st_uid, info.st_gid)
                output.write(original.replace(old, new))
            os.replace(name, file)
        finally:
            Path(name).unlink(missing_ok=True)
directory = Path("/data/nginx/default_www")
if directory.is_dir() and not directory.is_symlink():
    os.chown(directory, int(os.environ["PUID"]), int(os.environ["PGID"]))
    directory.chmod(0o755)
# Honor explicitly configured operator overrides in the main include
# files, rather than creating a duplicate directive at startup.
config = Path("/etc/nginx/nginx.conf")
custom = Path("/data/nginx/custom")
text = config.read_text()
for directive, includes in (
    ("worker_shutdown_timeout", ("root_top.conf", "root.conf")),
    ("proxy_headers_hash_max_size", ("http_top.conf", "http.conf")),
    ("proxy_headers_hash_bucket_size", ("http_top.conf", "http.conf")),
):
    pattern = r"(?m)^\s*" + directive + r"\s+[^;]+;[^\n]*\n?"
    if any((custom / name).is_file() and re.search(pattern, (custom / name).read_text()) for name in includes):
        text = re.sub(pattern, "", text, count=1)
if text != config.read_text():
    config.write_text(text)
for file in (Path("/var/www/html/index.html"), Path("/data/nginx/default_www/index.html")):
    if file.is_file() and not file.is_symlink():
        file.chmod(0o644)
        if file.parent == directory:
            os.chown(file, int(os.environ["PUID"]), int(os.environ["PGID"]))
PY
. /etc/s6-overlay/s6-rc.d/prepare/40-dynamic.sh
. /etc/s6-overlay/s6-rc.d/prepare/45-admin-port.sh
. /etc/s6-overlay/s6-rc.d/prepare/50-ipv6.sh
. /etc/s6-overlay/s6-rc.d/prepare/90-banner.sh
