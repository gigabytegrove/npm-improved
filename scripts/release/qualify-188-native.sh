#!/usr/bin/env bash
# Isolated AMD64 runtime. Real legacy dispatcher and updater package;
# only remote download and systemd service-state transport are simulated.
set -Eeuo pipefail
umask 077
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -e "${1:?work directory}")"
BASE="$(realpath -e "${2:?qualified previous build}")"
IMAGE=ghcr.io/gigabytegrove/npm-improved
OLD_VERSION="${NPMI_QUALIFY_OLD_VERSION:-1.8.6}"
case "$OLD_VERSION" in 1.8.2|1.8.4|1.8.5|1.8.6|1.8.7) ;; *) exit 2;; esac
OLD="$IMAGE:v$OLD_VERSION"
NEW="$IMAGE:v1.8.8"
LAB=""
TEST_IMAGE="npmi-188-qualification:${BASHPID}"
cleanup() {
  local rc=$?
  trap - EXIT
  set +e
  if [[ -n "$LAB" ]]; then
    if (( rc != 0 )); then
      docker exec "$LAB" docker ps -a </dev/null
      docker exec "$LAB" sh -c 'for d in /opt/npm-improved /opt/npm-improved-migration/app; do if [ -f "$d/data/update-status.json" ]; then cat "$d/data/update-status.json"; fi; done' </dev/null
    fi
    docker rm -fv "$LAB" >/dev/null
  fi
  docker image rm "$TEST_IMAGE" >/dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT
trap 'echo "Compatibility qualification failed at line $LINENO: $BASH_COMMAND" >&2' ERR
D() { docker exec "$LAB" docker "$@" </dev/null; }
L() { docker exec "$LAB" "$@" </dev/null; }
DI() { docker exec -i "$LAB" docker "$@"; }
DIND=docker:29-dind@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679
mkdir -p "$WORK/lab" "$WORK/legacy"
printf 'FROM %s\nRUN apk add --no-cache python3 tar bash coreutils curl openssl\n' "$DIND" > "$WORK/lab/Dockerfile"
docker build --pull=false -t "$TEST_IMAGE" "$WORK/lab"
LAB=$(docker run -d --name "npmi-188-runtime-${BASHPID}" --privileged --network none -e DOCKER_TLS_CERTDIR= "$TEST_IMAGE" dockerd --host=unix:///var/run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false)
ready=0
for ((i=0;i<90;i++)); do if D info >/dev/null 2>&1; then ready=1; break; fi; sleep 2; done
(( ready ))
[[ $(D info -f '{{.Driver}}') == overlay2 ]]
[[ $(readlink /proc/self/ns/net) != $(L readlink /proc/self/ns/net) ]]
[[ $(docker inspect -f '{{.HostConfig.NetworkMode}}' "$LAB") == none ]]
case "$OLD_VERSION" in
  1.8.7)
    OLD_HASH=945bea376deb3040dd3810ce8018d81d9ba64e6234cc0df63c0e685e6c54a7bf
    PACKAGE_HASH=30b58d03abdf0b56735a4553c918b70ed6deebe1d384a2803fa0fdabd6433766
    ;;
  1.8.6)
    OLD_HASH=02be242463bc66a8bad960d7c82c783e1e1447a8f1f6903f3daee4b23127f36c
    PACKAGE_HASH=fa4f341c805f4fef1957b5c181228b05031b7325a30f4b252b6769363e443b55
    ;;
  1.8.5)
    OLD_HASH=703d4c91c5455685f50954a720487edcdb89970549b50ff388552fcc22767ed9
    PACKAGE_HASH=de9a9141a1a4d930a8f5b758d32cd8e2969e5d9bd1c9b0a3c4d0f8dde0dfbb6a
    ;;
  1.8.4)
    OLD_HASH=32c50271d94dfcb2dc1bae8aeaf4f577dd4e10cbb613f89470a199dfdc834637
    PACKAGE_HASH=63a814319761ae4d39298436011ca16d66fd74c94d6226c73b72664348af53ae
    ;;
  1.8.2)
    OLD_HASH=6fca7692e3e392c28072d1f3c5799e2642fb16b42c921fed5e57644642c8143a
    PACKAGE_HASH=8b62cff292ce4a64933d6bbd788fe3b53de1bdf341f29790c95a6c92a39c088b
    ;;
esac
OLD_ASSETS="$WORK/legacy/v$OLD_VERSION"
mkdir -p "$OLD_ASSETS"
OLD_ARCHIVE="$OLD_ASSETS/npm-improved-v$OLD_VERSION-linux-amd64.tar.gz"
OLD_PACKAGE="$OLD_ASSETS/npm-improved-v$OLD_VERSION-host-updater.tar.gz"
if [[ ! -s "$OLD_ARCHIVE" ]]; then
  curl -fsSL --retry 3 "https://github.com/gigabytegrove/npm-improved/releases/download/v$OLD_VERSION/$(basename "$OLD_ARCHIVE")" -o "$OLD_ARCHIVE.tmp"
  mv "$OLD_ARCHIVE.tmp" "$OLD_ARCHIVE"
fi
printf '%s  %s\n' "$OLD_HASH" "$OLD_ARCHIVE" | sha256sum -c -
DI load < "$OLD_ARCHIVE"
DI load < "$WORK/dist/npm-improved-v1.8.8-linux-amd64.tar.gz"
if [[ ! -s "$OLD_PACKAGE" ]]; then
  curl -fsSL --retry 3 "https://github.com/gigabytegrove/npm-improved/releases/download/v$OLD_VERSION/$(basename "$OLD_PACKAGE")" -o "$OLD_PACKAGE.tmp"
  mv "$OLD_PACKAGE.tmp" "$OLD_PACKAGE"
fi
printf '%s  %s\n' "$PACKAGE_HASH" "$OLD_PACKAGE" | sha256sum -c -
tar -xzf "$OLD_PACKAGE" -C "$WORK/legacy"
git -C "$SOURCE" show cc20b759940a9a4c70b1e2bcb548e81bba0f9e43:deploy/compose.yaml > "$WORK/legacy/compose.yaml"
L mkdir -p /opt/qualification/bin /opt/qualification/assets /etc/systemd/system /run/systemd/system
for FILE in .version compose.firewall.yaml compose.yaml; do docker cp "$WORK/legacy/$FILE" "$LAB:/opt/qualification/$FILE"; done
docker cp "$WORK/legacy/scripts" "$LAB:/opt/qualification/scripts"
docker cp "$WORK/dist/npm-improved-v1.8.8-host-updater.tar.gz" "$LAB:/opt/qualification/assets/"
docker cp "$WORK/dist/npm-improved-v1.8.8-SHA256SUMS.txt" "$LAB:/opt/qualification/assets/"
REAL_DOCKER=$(L sh -c 'command -v docker')
[[ "$REAL_DOCKER" = /* ]]
printf '#!/bin/sh\nif [ "$1" = pull ] && [ "$#" = 2 ] && [ "$2" = "%s" ]; then exec "%s" image inspect "$2"; fi\nexec "%s" "$@"\n' "$NEW" "$REAL_DOCKER" "$REAL_DOCKER" | docker exec -i "$LAB" sh -c 'cat > /opt/qualification/bin/docker; chmod 0755 /opt/qualification/bin/docker'
printf '#!/bin/sh\ncase "$1" in is-active|is-enabled) exit 0;; *) echo "Unsupported qualification systemctl command: $*" >&2; exit 1;; esac\n' | docker exec -i "$LAB" sh -c 'cat > /opt/qualification/bin/systemctl; chmod 0755 /opt/qualification/bin/systemctl'
Q() { docker exec -e PATH="/opt/qualification/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" "$LAB" "$@" </dev/null; }
PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
login() {
  printf '{"identity":"qualification@example.test","secret":"%s"}' "$PASSWORD" | DI exec -i "$1" curl -fsS --max-time 30 -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/tokens | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
}
wait_health() {
  local cid="$1" until=$((SECONDS+240))
  while (( SECONDS < until )); do if D exec "$cid" /usr/bin/check-health >/dev/null 2>&1; then return; fi; sleep 2; done
  D logs --tail 100 "$cid"; return 1
}
ROOTS=(/opt/npm-improved)
if [[ "$OLD_VERSION" == 1.8.4 || "$OLD_VERSION" == 1.8.5 || "$OLD_VERSION" == 1.8.6 || "$OLD_VERSION" == 1.8.7 ]]; then ROOTS+=(/opt/npm-improved-migration/app); fi
for ROOT in "${ROOTS[@]}"; do
  echo "=== Unmodified v$OLD_VERSION native updater: $ROOT ==="
  L mkdir -p "$ROOT/data" "$ROOT/letsencrypt"
  L cp /opt/qualification/compose.yaml "$ROOT/compose.yaml"
  if [[ "$ROOT" == /opt/npm-improved-migration/app ]]; then
    L sed -i '/^    volumes:$/a\      - /var/run/docker.sock:/var/run/docker.sock' "$ROOT/compose.yaml"
    L sed -i "s/^name: npm-improved$/name: npm-improved-migration/" "$ROOT/compose.yaml"
  else
    L sed -i "/^  app:$/a\    container_name: npm-improved" "$ROOT/compose.yaml"
  fi
  printf '%s\n' "NPM_IMAGE=$OLD" "NPM_HOST_PROJECT_DIR=$ROOT" NPM_DEPLOYMENT_MODE=sqlite ADMIN_PORT=81 DISABLE_IPV6=true INITIAL_ADMIN_EMAIL=qualification@example.test "INITIAL_ADMIN_PASSWORD=$PASSWORD" | docker exec -i "$LAB" sh -c 'umask 077; cat > "$1/.env"' sh "$ROOT"
  C=(--project-directory "$ROOT" -f "$ROOT/compose.yaml" --env-file "$ROOT/.env")
  D compose "${C[@]}" up -d --no-build --pull never --wait --wait-timeout 300
  CID=$(D compose "${C[@]}" ps -q app)
  wait_health "$CID"
  TOKEN=$(login "$CID"); [[ -n "$TOKEN" ]]
  Q bash /opt/qualification/scripts/install-host-updater "$ROOT"
  ID=$(printf %s "$ROOT" | sha256sum | cut -c1-12)
  BIN="/usr/local/libexec/npm-improved/$ID"
  # Only the HTTPS downloader is substituted. The actual historical
  # package verifier, installer, and dispatcher run in the lab.
  L cp "$BIN/host-update-maintenance.py" /opt/qualification/maintenance-original.py
  docker exec -i "$LAB" sh -c 'cat > "$1/host-update-maintenance.py"; chmod 0755 "$1/host-update-maintenance.py"' sh "$BIN" <<'PY'
#!/usr/bin/env python3
import importlib.util
from pathlib import Path
spec = importlib.util.spec_from_file_location("maintenance", "/opt/qualification/maintenance-original.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
original = m.maintain
def local_download(url):
    name = url.rsplit("/", 1)[-1]
    if name not in ("npm-improved-v1.8.8-SHA256SUMS.txt", "npm-improved-v1.8.8-host-updater.tar.gz"):
        raise ValueError("Unexpected qualification asset: " + name)
    return (Path("/opt/qualification/assets") / name).read_bytes()
m.maintain = lambda root, version, force=False: original(root, version, downloader=local_download, force=force)
raise SystemExit(m.main())
PY
  L sh -c 'printf "legacy-data\n" > "$1/data/.qualification-marker"; printf "legacy-cert\n" > "$1/letsencrypt/.qualification-marker"' sh "$ROOT"
  # Simulate only the unpublished GitHub release metadata response. The
  # authenticated API, release selection, safety checks, queue and dispatcher
  # are unchanged. The candidate is the exact local compiled image.
  DI exec -i "$CID" node --input-type=module <<'JS'
import fs from "node:fs";
const name="/app/internal/remote-version.js";
const source=fs.readFileSync(name,"utf8");
const anchor="fetchUrl: (url) => {";
if(source.split(anchor).length!==2)throw Error("Unexpected discovery implementation");
const body={tag_name:"v1.8.8",draft:false,prerelease:false,assets:[{name:"npm-improved-v1.8.8-linux-amd64.tar.gz"}]};
fs.writeFileSync(name,source.replace(anchor,anchor+"\nif (url.endsWith('/releases/latest')) return Promise.resolve({statusCode:200,rawData:"+JSON.stringify(JSON.stringify(body))+"});\n"));
JS
  D restart "$CID" >/dev/null
  wait_health "$CID"
  TOKEN=$(login "$CID"); [[ -n "$TOKEN" ]]
  printf '{"password":"%s","channel":"stable"}' "$PASSWORD" | DI exec -i "$CID" curl -fsS --max-time 45 -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/version/update
  L test -f "$ROOT/data/host-update-request.json"
  Q python3 "$BIN/host-update-dispatch.py" "$ROOT"
  NEWCID=$(D compose "${C[@]}" ps -q app)
  [[ "$NEWCID" != "$CID" ]]
  wait_health "$NEWCID"
  [[ $(D inspect -f '{{.Name}}' "$NEWCID") == /npm-improved ]]
  [[ $(D inspect -f '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$NEWCID") == "$ROOT" ]]
  [[ $(D inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$NEWCID") == 1.8.8 ]]
  [[ $(L cat "$ROOT/data/.qualification-marker") == legacy-data ]]
  [[ $(L cat "$ROOT/letsencrypt/.qualification-marker") == legacy-cert ]]
  # Existing v1.8.5 volumes must adopt the new default without losing settings.
  policy_ready=0
  for ((i=0;i<90;i++)); do
    if D exec "$NEWCID" grep -Fq 'zone=npm_protection_standard:20m rate=250r/s;' /data/nginx/protection/policy.conf &&
       D exec "$NEWCID" grep -Fq 'burst=750 nodelay;' /data/nginx/protection/standard.conf; then
      policy_ready=1; break
    fi
    sleep 2
  done
  (( policy_ready ))
  D exec "$NEWCID" nginx -t
  echo "PASS: Persisted legacy protection policy reconciled to 1.8.8 defaults"
  L python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))["component_version"]=="1.8.8"' "$ROOT/data/host-updater-ready.json"
  for FILE in host-update-dispatch.py host-update-maintenance.py update-handoff.sh; do
    [[ $(L sha256sum "$BIN/$FILE" | cut -d " " -f1) == $(sha256sum "$SOURCE/scripts/$FILE" | cut -d " " -f1) ]]
  done
  [[ $(L cat "$ROOT/data/update-status.json" | python3 -c 'import json,sys; print(json.load(sys.stdin)["state"])') == completed ]]
  TOKEN=$(login "$NEWCID"); [[ -n "$TOKEN" ]]
  printf '{"password":"%s"}' "$PASSWORD" | DI exec -i "$NEWCID" curl -fsS --max-time 45 -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/version/update/restart
  L test -f "$ROOT/data/host-update-request.json"
  L test ! -e "$ROOT/data/embedded-update-request.json"
  Q python3 "$BIN/host-update-dispatch.py" "$ROOT"
  NEWCID=$(D compose "${C[@]}" ps -q app)
  wait_health "$NEWCID"
  [[ $(D inspect -f '{{.Name}}' "$NEWCID") == /npm-improved ]]
  TOKEN=$(login "$NEWCID"); [[ -n "$TOKEN" ]]
  echo "PASS: Existing native updater installed bridge, refreshed itself and handled authenticated restart: $ROOT"
  D compose "${C[@]}" down
  L rm -rf "$ROOT"
done
if [[ "$OLD_VERSION" == 1.8.2 ]]; then
  echo "PASS: Historical 1.8.2 native updater accepted v1.8.8"
  exit 0
fi
echo "=== Embedded compatibility deployment ==="
ROOT=/opt/npm-improved
L mkdir -p "$ROOT/data" "$ROOT/letsencrypt"
L chmod 0700 "$ROOT"
docker cp "$SOURCE/deploy/compose.yaml" "$LAB:$ROOT/compose.yaml"
printf '%s\n' "NPM_IMAGE=$NEW" ADMIN_PORT=81 DISABLE_IPV6=true INITIAL_ADMIN_EMAIL=qualification@example.test "INITIAL_ADMIN_PASSWORD=$PASSWORD" | docker exec -i "$LAB" sh -c 'umask 077; cat > /opt/npm-improved/.env'
C=(--project-directory "$ROOT" -f "$ROOT/compose.yaml" --env-file "$ROOT/.env")
D compose "${C[@]}" up -d --no-build --pull never --wait --wait-timeout 300
CID=$(D compose "${C[@]}" ps -q app)
wait_health "$CID"
ready=0
for ((i=0;i<60;i++)); do if D exec "$CID" cat /run/npm-improved/embedded-updater-ready.json 2>/dev/null | python3 -c 'import json,sys; assert json.load(sys.stdin)["ready"] is True' 2>/dev/null; then ready=1; break; fi; sleep 2; done
(( ready ))
TOKEN=$(login "$CID"); [[ -n "$TOKEN" ]]
printf '{"password":"%s"}' "$PASSWORD" | DI exec -i "$CID" curl -fsS --max-time 45 -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/version/update/restart
complete=0
for ((i=0;i<180;i++)); do if L cat "$ROOT/data/update-status.json" 2>/dev/null | python3 -c 'import json,sys; assert json.load(sys.stdin)["state"]=="completed"' 2>/dev/null; then complete=1; break; fi; sleep 2; done
(( complete ))
NEWCID=$(D compose "${C[@]}" ps -q app)
[[ "$NEWCID" != "$CID" ]]
wait_health "$NEWCID"
TOKEN=$(login "$NEWCID"); [[ -n "$TOKEN" ]]
echo "PASS: Dual-label embedded restart and authentication"
echo "NPMI 1.8.8 NATIVE UPGRADE AND EMBEDDED RESTART QUALIFICATION PASSED"
