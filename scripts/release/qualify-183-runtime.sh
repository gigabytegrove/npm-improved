#!/usr/bin/env bash
# Runtime qualification only: no production Docker socket or host network.
set -Eeuo pipefail
umask 077
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -e "${1:?Usage: qualify-183-runtime.sh BUILD_DIRECTORY}")"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
IMAGE=ghcr.io/gigabytegrove/npm-improved:v1.8.3
ARCHIVE="$WORK/dist/npm-improved-v1.8.3-linux-amd64.tar.gz"
DIND=docker:29-dind@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679
LAB=""
WATCH=""
PASSED=0
[[ $(id -u) == 0 && $(hostname -s) == dockeradm ]]
mkdir -p "$WORK/logs"
exec > >(tee -a "$WORK/logs/runtime-qualification.log") 2>&1
D() { docker exec "$LAB" docker "$@" </dev/null; }
DI() { docker exec -i "$LAB" docker "$@"; }
L() { docker exec "$LAB" "$@" </dev/null; }
value() {
    python3 -c 'import json,sys; v=json.load(sys.stdin)[sys.argv[1]]; print(str(v).lower() if isinstance(v,bool) else v)' "$1"
}
cleanup() {
    local rc=$?
    trap - EXIT
    set +e
    if [[ -n "$WATCH" ]]; then kill "$WATCH" 2>/dev/null; wait "$WATCH" 2>/dev/null; fi
    if [[ -n "$LAB" ]]; then
        if (( ! PASSED )); then
            D ps -a
            L cat /opt/npm-improved/data/update-status.json
            L cat /opt/npm-improved/.npmi-update-journal.json
            D logs --tail 150 npm-improved
            docker logs --tail 80 "$LAB"
        fi
        docker rm -fv "$LAB" >/dev/null
    fi
    if (( ! PASSED )); then echo 'RUNTIME QUALIFICATION FAILED'; (( rc != 0 )) || rc=1; fi
    exit "$rc"
}
trap cleanup EXIT
trap 'echo "FAILED line $LINENO: $BASH_COMMAND" >&2' ERR
wait_ready() {
    local deadline=$((SECONDS+300))
    while (( SECONDS < deadline )); do
        if D exec npm-improved /usr/bin/check-health >/dev/null 2>&1 &&
           [[ $(D exec npm-improved cat /run/npm-improved/embedded-updater-ready.json 2>/dev/null | value ready || true) == true ]]; then return 0; fi
        sleep 2
    done
    echo 'Application/updater readiness timeout' >&2; return 1
}
wait_outcome() {
    local expected="$1" deadline=$((SECONDS+360)) state previous=""
    while (( SECONDS < deadline )); do
        state=$(L cat /opt/npm-improved/data/update-status.json 2>/dev/null | value state || true)
        if [[ "$state" != "$previous" ]]; then echo "Update state: $state"; previous="$state"; fi
        [[ "$state" != "$expected" ]] || return 0
        case "$state" in completed|rolled_back|failed) return 1;; esac
        sleep 2
    done
    return 1
}
assert_single() {
    [[ $(D ps -aq | wc -l) == 1 ]]
    [[ $(D inspect -f '{{.State.Running}} {{.HostConfig.NetworkMode}}' npm-improved) == 'true host' ]]
}
(cd "$WORK/dist"; sha256sum -c npm-improved-v1.8.3-SHA256SUMS.txt)
echo '=== Starting isolated overlay2 qualification daemon ==='
if ! docker image inspect "$DIND" >/dev/null 2>&1; then docker pull "$DIND"; fi
LAB=$(docker run -d --name "npmi-183-runtime-test-$$" --privileged --network none \
    -e DOCKER_TLS_CERTDIR= "$DIND" dockerd --host=unix:///var/run/docker.sock \
    --storage-driver=overlay2 --iptables=false --ip6tables=false)
ready=0
for ((i=0;i<90;i++)); do
    if D info >/dev/null 2>&1; then ready=1; break; fi
    [[ $(docker inspect -f '{{.State.Running}}' "$LAB") == true ]] || break
    sleep 2
done
(( ready ))
[[ $(D info -f '{{.Driver}}') == overlay2 ]]
[[ $(readlink /proc/self/ns/net) != $(L readlink /proc/self/ns/net) ]]
[[ $(docker inspect -f '{{.HostConfig.NetworkMode}}' "$LAB") == none ]]
echo '=== Loading compiled image (overlay2) ==='
DI load < "$ARCHIVE"
[[ $(D image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$IMAGE") == "$PIN" ]]
L mkdir -p /opt/npm-improved/data /opt/npm-improved/letsencrypt
L chmod 0700 /opt/npm-improved
docker cp "$SOURCE/deploy/compose.yaml" "$LAB:/opt/npm-improved/compose.yaml"
PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
printf '%s\n' "NPM_IMAGE=$IMAGE" 'ADMIN_PORT=81' 'DISABLE_IPV6=true' \
    'INITIAL_ADMIN_EMAIL=qualification@example.test' "INITIAL_ADMIN_PASSWORD=$PASSWORD" |
    docker exec -i "$LAB" sh -c 'umask 077; cat > /opt/npm-improved/.env'
C=(--project-directory /opt/npm-improved --env-file /opt/npm-improved/.env -f /opt/npm-improved/compose.yaml)
D compose "${C[@]}" up -d --no-build --pull never
wait_ready
assert_single
D exec npm-improved nginx -t
D exec npm-improved curl -fsS http://127.0.0.1/ | grep -F 'Host not configured'
echo 'PASS: Fresh installation, embedded updater, branded page'
login() {
    printf '{"identity":"qualification@example.test","secret":"%s"}' "$PASSWORD" |
        DI exec -i npm-improved curl -fsS --max-time 30 -H 'Content-Type: application/json' --data-binary @- http://127.0.0.1:81/api/tokens | value token
}
TOKEN=$(login)
[[ -n "$TOKEN" && "$TOKEN" != None ]]
api() {
    printf '%s' "$3" | DI exec -i npm-improved curl --fail-with-body -sS --max-time 45 \
        -X "$1" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' --data-binary @- "http://127.0.0.1:81/api/$2"
}
echo '=== Real firewall traffic ==='
D network create --internal --subnet 172.31.250.0/24 --gateway 172.31.250.1 npmi-qualification
client() {
    D run --rm --network npmi-qualification --ip "$1" --no-healthcheck \
        --entrypoint /usr/bin/curl "$IMAGE" -fsS --max-time 5 "http://172.31.250.1:$2/" -o /dev/null
}
client 172.31.250.10 81
client 172.31.250.11 81
result=$(api PUT instance-security/ '{"enabled":true,"mode":"static","state":"active","trustedNetworks":["172.31.250.10/32"]}')
[[ $(printf '%s' "$result" | value enforced) == true ]]
api POST instance-security/confirm '{}' >/dev/null
client 172.31.250.10 81
if client 172.31.250.11 81; then echo 'FAIL: Untrusted management traffic accepted'; exit 1; else [[ $? == 28 ]]; fi
client 172.31.250.11 80
# Deliberately remove the owned rule chain contents in the isolated namespace.
D exec npm-improved nft flush chain inet npmi_instance incoming
restored=0
for ((i=0;i<10;i++)); do
    rules=$(D exec npm-improved nft list chain inet npmi_instance incoming)
    if [[ "$rules" == *'drop'* ]]; then restored=1; break; fi
    sleep 2
done
(( restored ))
if client 172.31.250.11 81; then echo 'FAIL: Firewall drift not repaired'; exit 1; else [[ $? == 28 ]]; fi
result=$(api PUT instance-security/enabled '{"enabled":false}')
[[ $(printf '%s' "$result" | value enabled) == false ]]
[[ $(D exec npm-improved nft list tables) != *'table inet npmi_instance'* ]]
client 172.31.250.11 81
D network rm npmi-qualification
echo 'PASS: Firewall enforcement, drift recovery, and disabling'
L sh -c 'printf "data-test\n" > /opt/npm-improved/data/.qualification-marker; printf "cert-test\n" > /opt/npm-improved/letsencrypt/.qualification-marker'
HASHES=$(L sha256sum /opt/npm-improved/data/.qualification-marker /opt/npm-improved/letsencrypt/.qualification-marker /opt/npm-improved/.env)
verify_data() {
    [[ $(L sha256sum /opt/npm-improved/data/.qualification-marker /opt/npm-improved/letsencrypt/.qualification-marker /opt/npm-improved/.env) == "$HASHES" ]]
    D exec npm-improved node -e 'const DB=require("/app/node_modules/better-sqlite3");const db=new DB("/data/database.sqlite",{readonly:true});if(db.pragma("quick_check",{simple:true})!=="ok")process.exit(1);db.close();console.log("SQLite integrity: OK");'
    TOKEN=$(login); [[ -n "$TOKEN" && "$TOKEN" != None ]]
}
echo '=== Real embedded replacement ==='
OLD=$(D inspect -f '{{.Id}}' npm-improved)
api POST version/update/restart "{\"password\":\"$PASSWORD\"}" >/dev/null
wait_outcome completed
wait_ready
assert_single
NEW=$(D inspect -f '{{.Id}}' npm-improved)
[[ "$NEW" != "$OLD" ]]
if D inspect "$OLD" >/dev/null 2>&1; then echo 'FAIL: Retired container remains'; exit 1; fi
verify_data
D compose "${C[@]}" config --quiet
echo 'PASS: Replacement, persistent files, unchanged Compose reference and authentication'
echo '=== Automatic rollback after forced candidate failure ==='
OLD="$NEW"
(
    deadline=$((SECONDS+300))
    while (( SECONDS < deadline )); do
        row=$(D inspect -f '{{.Id}} {{.State.Running}}' npm-improved 2>/dev/null || true)
        read -r cid running <<< "$row" || true
        if [[ -n "${cid:-}" && "$cid" != "$OLD" && "${running:-}" == true ]]; then
            echo "Forcing candidate failure: $cid"
            L sh -c 'printf "candidate-change\n" > /opt/npm-improved/data/.qualification-marker'
            D kill "$cid" >/dev/null
            exit 0
        fi
        sleep 0.2
    done
    exit 1
) &
WATCH=$!
api POST version/update/restart "{\"password\":\"$PASSWORD\"}" >/dev/null
wait "$WATCH"
WATCH=""
wait_outcome rolled_back
wait_ready
assert_single
[[ $(D inspect -f '{{.Id}}' npm-improved) == "$OLD" ]]
verify_data
PASSED=1
echo 'PASS: Automatic rollback and recovery of modified persistent data'
echo 'NPMI 1.8.3 AMD64 RUNTIME QUALIFICATION PASSED'
