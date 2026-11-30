#!/usr/bin/env bash
# Actual unmodified 1.8.3 embedded updater -> compatibility RC -> stable.
# Substitute only unpublished release HTTPS transport; archive validation,
# API authorization, persistent state, replacement and rollback code are real.
set -Eeuo pipefail
umask 077
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -e "${1:?}")"
BASE="$(realpath -e "${2:?}")"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
IMAGE=ghcr.io/gigabytegrove/npm-improved
TEST_IMAGE="npmi-185-embedded:${BASHPID}"
LAB=""
cleanup() {
  local rc=$?
  trap - EXIT
  set +e
  if [[ -n "$LAB" ]]; then
    if (( rc )); then
      docker exec "$LAB" docker ps -a </dev/null
      docker exec "$LAB" sh -c 'cat /opt/npm-improved/data/update-status.json 2>/dev/null; tail -n 50 /opt/qualification/proxy.log 2>/dev/null' </dev/null
    fi
    docker rm -fv "$LAB" >/dev/null
  fi
  docker image rm "$TEST_IMAGE" >/dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT
D() { docker exec "$LAB" docker "$@" </dev/null; }
L() { docker exec "$LAB" "$@" </dev/null; }
DI() { docker exec -i "$LAB" docker "$@"; }
mkdir -p "$WORK/embedded-lab"
printf 'FROM %s\nRUN apk add --no-cache python3 tar bash coreutils curl openssl\n' docker:29-dind@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679 > "$WORK/embedded-lab/Dockerfile"
docker build --pull=false -t "$TEST_IMAGE" "$WORK/embedded-lab"
LAB=$(docker run -d --name "npmi-185-embedded-${BASHPID}" --privileged --network none -e DOCKER_TLS_CERTDIR= "$TEST_IMAGE" dockerd --host=unix:///var/run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false)
ready=0
for ((i=0;i<90;i++)); do if D info >/dev/null 2>&1; then ready=1; break; fi; sleep 2; done
(( ready ))
[[ $(D info -f '{{.Driver}}') == overlay2 ]]
[[ $(readlink /proc/self/ns/net) != $(L readlink /proc/self/ns/net) ]]
[[ $(docker inspect -f '{{.HostConfig.NetworkMode}}' "$LAB") == none ]]
DI load < "$BASE/dist/npm-improved-v1.8.3-linux-amd64.tar.gz"
L mkdir -p /opt/npm-improved/data /opt/npm-improved/letsencrypt /opt/qualification
L chmod 0700 /opt/npm-improved
for TAG in v1.8.5 v1.8.5-rc.1; do
  for SUFFIX in linux-amd64.tar.gz SHA256SUMS.txt; do
    docker cp "$WORK/dist/npm-improved-$TAG-$SUFFIX" "$LAB:/opt/qualification/"
  done
done
docker cp "$SOURCE/scripts/release/qualification-release-proxy.py" "$LAB:/opt/qualification/proxy.py"
L openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=api.github.com -addext subjectAltName=DNS:api.github.com,DNS:github.com -keyout /opt/qualification/fixture.key -out /opt/qualification/fixture.pem
L cp /opt/qualification/fixture.pem /opt/npm-improved/data/qualification-ca.pem
L chmod 0644 /opt/npm-improved/data/qualification-ca.pem
docker exec -d "$LAB" sh -c 'exec python3 /opt/qualification/proxy.py /opt/qualification "$1" > /opt/qualification/proxy.log 2>&1' sh "$PIN"
L curl --retry 10 --retry-connrefused --retry-delay 1 --cacert /opt/qualification/fixture.pem --proxy http://127.0.0.1:18443 -fsS https://api.github.com/repos/gigabytegrove/npm-improved/releases/latest >/dev/null
git -C "$SOURCE" show 524c2f562af9b0b2e9e89e3fabd012368b8d09a9:deploy/compose.yaml > "$WORK/embedded-lab/compose.yaml"
# Scope the fixture CA/proxy to this disposable container only. Both the Node
# release discovery and Go updater see the same authenticated release assets.
python3 - "$WORK/embedded-lab/compose.yaml" <<'PY'
from pathlib import Path
import sys
p=Path(sys.argv[1])
s=p.read_text()
anchor="    environment:\n"
assert s.count(anchor)==1
s=s.replace(anchor,anchor+"      HTTPS_PROXY: http://127.0.0.1:18443\n      HTTP_PROXY: http://127.0.0.1:18443\n      NO_PROXY: localhost,127.0.0.1\n      SSL_CERT_FILE: /data/qualification-ca.pem\n      NODE_EXTRA_CA_CERTS: /data/qualification-ca.pem\n      IP_RANGES_FETCH_ENABLED: 'false'\n")
p.write_text(s)
PY
docker cp "$WORK/embedded-lab/compose.yaml" "$LAB:/opt/npm-improved/compose.yaml"
PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
printf '%s\n' "NPM_IMAGE=$IMAGE:v1.8.3" ADMIN_PORT=81 DISABLE_IPV6=true INITIAL_ADMIN_EMAIL=qualification@example.test "INITIAL_ADMIN_PASSWORD=$PASSWORD" | docker exec -i "$LAB" sh -c 'umask 077; cat > /opt/npm-improved/.env'
C=(--project-directory /opt/npm-improved -f /opt/npm-improved/compose.yaml --env-file /opt/npm-improved/.env)
D compose "${C[@]}" up -d --no-build --pull never --wait --wait-timeout 300
login() {
  printf '{"identity":"qualification@example.test","secret":"%s"}' "$PASSWORD" | DI exec -i "$1" curl -fsS --max-time 30 -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/tokens | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
}
wait_ready() {
  local deadline=$((SECONDS+300))
  while (( SECONDS < deadline )); do
    if D exec npm-improved /usr/bin/check-health >/dev/null 2>&1 &&
       D exec npm-improved cat /run/npm-improved/embedded-updater-ready.json 2>/dev/null | python3 -c 'import json,sys; assert json.load(sys.stdin)["ready"] is True' 2>/dev/null; then return; fi
    sleep 2
  done
  return 1
}
wait_ready
L sh -c 'printf "preserve-data\n" > /opt/npm-improved/data/.qualification-marker; printf "preserve-cert\n" > /opt/npm-improved/letsencrypt/.qualification-marker'
for TARGET in v1.8.5-rc.1 v1.8.5; do
  CHANNEL=stable
  [[ "$TARGET" != v1.8.5-rc.1 ]] || CHANNEL=alpha
  CID=$(D inspect -f '{{.Id}}' npm-improved)
  TOKEN=$(login "$CID")
  printf '{"password":"%s","channel":"%s"}' "$PASSWORD" "$CHANNEL" | DI exec -i "$CID" curl -fsS --max-time 60 -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/version/update
  deadline=$((SECONDS+1800))
  complete=0
  while (( SECONDS < deadline )); do
    STATUS=$(L cat /opt/npm-improved/data/update-status.json 2>/dev/null || true)
    STATE=$(python3 -c 'import json,sys; print(json.load(sys.stdin).get("state",""))' <<< "$STATUS" 2>/dev/null || true)
    if [[ "$STATE" == completed ]]; then complete=1; break; fi
    if [[ "$STATE" == failed || "$STATE" == rolled_back ]]; then printf '%s\n' "$STATUS"; exit 1; fi
    sleep 3
  done
  (( complete ))
  wait_ready
  NEWCID=$(D inspect -f '{{.Id}}' npm-improved)
  [[ "$NEWCID" != "$CID" ]]
  [[ $(D inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' "$NEWCID") == "${TARGET#v}" ]]
  [[ $(L cat /opt/npm-improved/data/.qualification-marker) == preserve-data ]]
  [[ $(L cat /opt/npm-improved/letsencrypt/.qualification-marker) == preserve-cert ]]
  TOKEN=$(login "$NEWCID"); [[ -n "$TOKEN" ]]
  echo "PASS: Actual embedded updater installed $TARGET through authenticated API and verified archive fallback"
done
# Exercise the real immutable previous-image rollback. Both bridge variants
# are fully embedded-capable, and the candidate database schema is unchanged.
CID=$(D inspect -f '{{.Id}}' npm-improved)
TOKEN=$(login "$CID")
printf '{"password":"%s"}' "$PASSWORD" | DI exec -i "$CID" curl -fsS --max-time 45 -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" --data-binary @- http://127.0.0.1:81/api/version/update/rollback
deadline=$((SECONDS+600)); complete=0
while (( SECONDS < deadline )); do
  STATE=$(L cat /opt/npm-improved/data/update-status.json 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin)["state"])' 2>/dev/null || true)
  if [[ "$STATE" == rolled_back || "$STATE" == completed ]]; then complete=1; break; fi
  [[ "$STATE" != failed ]] || exit 1
  sleep 2
done
(( complete ))
wait_ready
[[ $(D inspect -f '{{index .Config.Labels "org.opencontainers.image.version"}}' npm-improved) == 1.8.5-rc.1 ]]
[[ $(L cat /opt/npm-improved/data/.qualification-marker) == preserve-data ]]
echo "NPMI 1.8.5 EMBEDDED COMPATIBILITY UPGRADE AND ROLLBACK PASSED"
