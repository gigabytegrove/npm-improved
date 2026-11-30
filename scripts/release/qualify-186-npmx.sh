#!/usr/bin/env bash
# Two real NPMi nodes, real signed pairing/heartbeat/snapshot scheduler.
# Isolated network; no production container, storage or socket mounted.
set -Eeuo pipefail
umask 077
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -e "${1:?}")"
IMAGE=ghcr.io/gigabytegrove/npm-improved:v1.8.6
DIND=docker:29-dind@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679
TEST_IMAGE="npmi-186-npmx:${BASHPID}"
NET="npmi-186-npmx-${BASHPID}"
P="" S="" WATCH=""
cleanup() {
  local rc=$?
  trap - EXIT
  set +e
  [[ -z "$WATCH" ]] || { kill "$WATCH" 2>/dev/null; wait "$WATCH" 2>/dev/null; }
  for lab in "$P" "$S"; do
    if [[ -n "$lab" ]]; then
      if ((rc)); then docker exec "$lab" docker logs --tail 150 npm-improved </dev/null; fi
      docker rm -fv "$lab" >/dev/null
    fi
  done
  docker network rm "$NET" >/dev/null 2>&1 || true
  docker image rm "$TEST_IMAGE" >/dev/null 2>&1 || true
  exit "$rc"
}
trap cleanup EXIT
trap 'echo "NPMX qualification failed at line $LINENO: $BASH_COMMAND" >&2' ERR
mkdir -p "$WORK/npmx-lab"
printf 'FROM %s\nRUN apk add --no-cache python3 tar bash coreutils curl openssl\n' "$DIND" > "$WORK/npmx-lab/Dockerfile"
docker build --pull=false -t "$TEST_IMAGE" "$WORK/npmx-lab"
docker network create --internal "$NET" >/dev/null
[[ $(docker network inspect -f '{{.Internal}}' "$NET") == true ]]
P=$(docker run -d --name "$NET-primary" --privileged --network "$NET" -e DOCKER_TLS_CERTDIR= "$TEST_IMAGE" dockerd --host=unix:///var/run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false)
S=$(docker run -d --name "$NET-secondary" --privileged --network "$NET" -e DOCKER_TLS_CERTDIR= "$TEST_IMAGE" dockerd --host=unix:///var/run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false)
L() { local lab="$1"; shift; docker exec "$lab" "$@" </dev/null; }
D() { local lab="$1"; shift; L "$lab" docker "$@"; }
N() { local lab="$1"; shift; D "$lab" exec -w /app npm-improved node --input-type=module -e "$@"; }
PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
for lab in "$P" "$S"; do
  ready=0
  for ((i=0;i<90;i++)); do if D "$lab" info >/dev/null 2>&1; then ready=1; break; fi; sleep 2; done
  (( ready ))
  [[ $(D "$lab" info -f '{{.Driver}}') == overlay2 ]]
  [[ $(readlink /proc/self/ns/net) != $(L "$lab" readlink /proc/self/ns/net) ]]
  docker exec -i "$lab" docker load < "$WORK/dist/npm-improved-v1.8.6-linux-amd64.tar.gz"
  L "$lab" mkdir -p /opt/npm-improved/data /opt/npm-improved/letsencrypt /opt/qualification
  L "$lab" chmod 0700 /opt/npm-improved
  docker cp "$SOURCE/deploy/compose.yaml" "$lab:/opt/npm-improved/compose.yaml"
  L "$lab" sed -i '/^    environment:$/a\      IP_RANGES_FETCH_ENABLED: "false"' /opt/npm-improved/compose.yaml
  printf '%s\n' "NPM_IMAGE=$IMAGE" ADMIN_PORT=81 DISABLE_IPV6=true INITIAL_ADMIN_EMAIL=qualification@example.test "INITIAL_ADMIN_PASSWORD=$PASSWORD" | docker exec -i "$lab" sh -c 'umask 077; cat > /opt/npm-improved/.env'
  D "$lab" compose --project-directory /opt/npm-improved -f /opt/npm-improved/compose.yaml --env-file /opt/npm-improved/.env up -d --no-build --pull never --wait --wait-timeout 300
  D "$lab" exec npm-improved /usr/bin/check-health
  docker cp "$SOURCE/scripts/release/qualification-traffic.py" "$lab:/opt/qualification/traffic.py"
  docker exec -d "$lab" sh -c 'exec python3 /opt/qualification/traffic.py upstream'
done
PIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$P")
SIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$S")
[[ -n "$PIP" && -n "$SIP" && "$PIP" != "$SIP" ]]
L "$S" curl -fsS "http://$PIP:81/api/" >/dev/null

# TLS and ordinary long-lived HTTP proxy traffic use an actual fixture
# upstream. The certificate and custom server are replicated by NPMX.
L "$P" mkdir -p /opt/npm-improved/data/custom_ssl/qualification /opt/npm-improved/data/nginx/custom
L "$P" openssl req -x509 -nodes -newkey rsa:2048 -days 1 -subj /CN=traffic.qualification.test -addext subjectAltName=DNS:traffic.qualification.test,IP:127.0.0.1 -keyout /opt/npm-improved/data/custom_ssl/qualification/test.key -out /opt/npm-improved/data/custom_ssl/qualification/test.crt
docker exec -i "$P" sh -c 'cat > /opt/npm-improved/data/nginx/custom/http.conf' <<'NGINX'
server {
  listen 80;
  server_name traffic.qualification.test;
  location / {
    proxy_pass http://127.0.0.1:19090;
    proxy_buffering off;
    proxy_read_timeout 30s;
  }
}
server {
  listen 443 ssl;
  server_name traffic.qualification.test;
  ssl_certificate /data/custom_ssl/qualification/test.crt;
  ssl_certificate_key /data/custom_ssl/qualification/test.key;
  location / {
    proxy_pass http://127.0.0.1:19090;
    proxy_buffering off;
    proxy_read_timeout 30s;
  }
}
NGINX
D "$P" exec npm-improved nginx -t
D "$P" exec npm-improved nginx -s reload
docker cp "$P:/opt/npm-improved/data/custom_ssl/qualification/test.crt" "$WORK/npmx-lab/test.crt"
docker cp "$WORK/npmx-lab/test.crt" "$S:/opt/qualification/test.crt"

# Call the actual pairing implementation in the initialized application
# environment. The subsequent snapshot traffic runs through the real
# secondary scheduler and signed HTTP peer protocol.
CODE=$(N "$P" '
import db from "/app/db.js";
import sync from "/app/internal/instance-sync.js";
const url=process.argv[1];
try {
 await sync.updateSettings({enabled:true,role:"primary",nodeName:"qualification-primary",publicUrl:url,intervalSeconds:30});
 const result=await sync.createPairingCode({primaryUrl:url});
 console.log("PAIR="+result.pairingCode);
 await db().destroy();process.exit(0);
} catch(err){console.error(err);process.exit(1);}
' "http://$PIP:81" | sed -n 's/^PAIR=//p')
[[ -n "$CODE" ]]
N "$S" '
import db from "/app/db.js";
import sync from "/app/internal/instance-sync.js";
try {
 await sync.joinNpmxPairing(process.argv[1]);
 const status=await sync.updateSettings({enabled:true,role:"secondary",nodeName:"qualification-secondary",publicUrl:process.argv[2],approveRecoverySync:true,intervalSeconds:30});
 if(!status.enabled || status.role!=="secondary")throw Error("Pairing failed");
 await db().destroy();process.exit(0);
} catch(err){console.error(err);process.exit(1);}
' "$CODE" "http://$SIP:81"
# The app's timer sees the persisted pairing, independently of the test CLI.
D "$S" restart npm-improved >/dev/null
deadline=$((SECONDS+300)); ready=0
while (( SECONDS < deadline )); do
  if L "$S" curl -fsS --max-time 5 -H 'Host: traffic.qualification.test' http://127.0.0.1/health | grep -Fxq npmi-upstream-ok &&
     L "$S" curl -fsS --max-time 5 --cacert /opt/qualification/test.crt --resolve traffic.qualification.test:443:127.0.0.1 https://traffic.qualification.test/health | grep -Fxq npmi-upstream-ok; then ready=1; break; fi
  sleep 3
done
(( ready ))
identity() {
  N "$1" 'import db from "/app/db.js";import sync from "/app/internal/instance-sync.js";const v=await sync.getStatus();console.log("NODE="+v.nodeId+":"+v.role);await db().destroy();process.exit(0);' | sed -n 's/^NODE=//p'
}
PIDENT=$(identity "$P"); SIDENT=$(identity "$S")
[[ "$PIDENT" == *:primary && "$SIDENT" == *:secondary && "$PIDENT" != "$SIDENT" ]]

# Use the authenticated management API to change the real persistent policy.
TOKEN=$(L "$P" curl -fsS --max-time 30 -H 'Content-Type: application/json' \
  --data "{\"identity\":\"qualification@example.test\",\"secret\":\"$PASSWORD\"}" \
  http://127.0.0.1:81/api/tokens | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')
[[ -n "$TOKEN" ]]
L "$P" curl -fsS --max-time 60 -X PUT -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  --data '{"value":"standard","meta":{"trusted_networks":[],"standard_requests_per_second":400,"standard_burst":1200,"standard_connections":256}}' \
  http://127.0.0.1:81/api/settings/http-protection >/dev/null
deadline=$((SECONDS+180)); policy_ready=0
while (( SECONDS < deadline )); do
  if D "$S" exec npm-improved grep -Fq 'zone=npm_protection_standard:20m rate=400r/s;' /data/nginx/protection/policy.conf &&
     D "$S" exec npm-improved grep -Fq 'burst=1200 nodelay;' /data/nginx/protection/standard.conf &&
     D "$S" exec npm-improved grep -Fq 'limit_conn npm_protection_conn 256;' /data/nginx/protection/standard.conf; then
    policy_ready=1; break
  fi
  sleep 3
done
(( policy_ready ))
for lab in "$P" "$S"; do
  D "$lab" exec npm-improved nginx -t
  D "$lab" exec npm-improved grep -Fq 'zone=npm_protection_standard:20m rate=400r/s;' /data/nginx/protection/policy.conf
  D "$lab" exec npm-improved grep -Fq 'burst=1200 nodelay;' /data/nginx/protection/standard.conf
  D "$lab" exec npm-improved grep -Fq 'burst=20 nodelay;' /data/nginx/protection/aggressive.conf
done
echo "PASS: Authenticated Standard tuning synchronized across NPMX; Aggressive preserved"


# Begin live requests before a genuine configuration change. The old stream
# can reconnect at the five-minute graceful retirement deadline.
L "$S" sh -c 'printf "127.0.0.1 traffic.qualification.test\n" >> /etc/hosts'
L "$S" python3 /opt/qualification/traffic.py client 780 > "$WORK/logs/npmx-traffic.log" 2>&1 &
WATCH=$!
sleep 10
L "$P" sh -c 'printf "\n# NPMX qualification change\n" >> /opt/npm-improved/data/nginx/custom/http.conf'
deadline=$((SECONDS+120)); changed=0
while (( SECONDS < deadline )); do
  if L "$S" grep -Fq '# NPMX qualification change' /opt/npm-improved/data/nginx/custom/http.conf; then changed=1; break; fi
  sleep 3
done
(( changed ))
sleep 15
RELOAD=$(L "$S" cat /opt/npm-improved/data/nginx/.last-reload)
[[ -n "$RELOAD" ]]
SYNC_START=$(D "$S" logs npm-improved 2>&1 | grep -c 'unchanged; no writes' || true)
sample() {
  D "$S" exec npm-improved python3 -c '
from pathlib import Path
pss=0
retired=0
workers=0
for p in Path("/proc").glob("[0-9]*"):
    try:
        cmd=(p/"cmdline").read_bytes().replace(b"\x00",b" ")
        if (p/"comm").read_text().strip() == "nginx" and b"nginx: worker process" in cmd:
            workers+=1
            retired+=b"shutting down" in cmd
        for line in (p/"smaps_rollup").read_text().splitlines():
            if line.startswith("Pss:"):
                pss+=int(line.split()[1]);break
    except (OSError,ValueError):
        continue
print(pss,workers,retired)
'
}
read -r BASE_PSS BASE_WORKERS BASE_RETIRED <<< "$(sample)"
(( BASE_PSS > 0 && BASE_WORKERS > 0 ))
printf 'timestamp pss_kib workers retired\n' > "$WORK/logs/npmx-memory.log"
deadline=$((SECONDS+540))
while (( SECONDS < deadline )); do
  [[ $(L "$S" cat /opt/npm-improved/data/nginx/.last-reload) == "$RELOAD" ]]
  kill -0 "$WATCH"
  printf '%s %s\n' "$(date -Is)" "$(sample)" | tee -a "$WORK/logs/npmx-memory.log"
  sleep 30
done
read -r END_PSS END_WORKERS END_RETIRED <<< "$(sample)"
(( END_RETIRED == 0 && END_WORKERS <= BASE_WORKERS ))
# A bounded lab regression gate, not a universal production memory limit.
ALLOW=$((BASE_PSS/4)); (( ALLOW >= 131072 )) || ALLOW=131072
(( END_PSS <= BASE_PSS + ALLOW ))
[[ $(L "$S" cat /opt/npm-improved/data/nginx/.last-reload) == "$RELOAD" ]]
SYNC_END=$(D "$S" logs npm-improved 2>&1 | grep -c 'unchanged; no writes' || true)
(( SYNC_END >= SYNC_START + 8 ))
[[ $(identity "$P") == "$PIDENT" && $(identity "$S") == "$SIDENT" ]]
wait "$WATCH"; WATCH=""
cat "$WORK/logs/npmx-traffic.log"
grep -Fq 'PASS: continuous default HTTP' "$WORK/logs/npmx-traffic.log"
D "$S" exec npm-improved nginx -t
D "$S" exec npm-improved /usr/bin/check-health
echo "PASS: $((SYNC_END-SYNC_START)) unchanged signed snapshots without a reload; worker retirement bounded; PSS $BASE_PSS -> $END_PSS KiB"
echo "NPMI 1.8.6 TWO NODE NPMX TRAFFIC AND RESOURCE QUALIFICATION PASSED"
