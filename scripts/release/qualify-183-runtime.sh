#!/usr/bin/env bash
# Runtime qualification only: no production Docker socket or host network.
set -Eeuo pipefail
umask 077
SOURCE="${NPMI_RUNTIME_SOURCE:-$(cd "$(dirname "$0")/../.." && pwd)}"
WORK="$(realpath -e "${1:?Usage: qualify-183-runtime.sh BUILD_DIRECTORY}")"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
SCOPE="${2:-all}"
case "$SCOPE" in all|legacy) ;; *) echo "Usage: $0 BUILD_DIRECTORY [all|legacy]" >&2; exit 2;; esac
IMAGE=ghcr.io/gigabytegrove/npm-improved:v1.8.3
ARCHIVE="$WORK/dist/npm-improved-v1.8.3-linux-amd64.tar.gz"
DIND=docker:29-dind@sha256:788c403e819858c41171119a6fa32ac79431d3ea5b50596a9712a5a7db5a1679
TEST_IMAGE="npmi-qualification:${PIN:0:12}"
EXPECTED_CONTAINERS=1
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
    docker image rm "$TEST_IMAGE" >/dev/null 2>&1 || true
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
    [[ $(D ps -aq | wc -l) == "$EXPECTED_CONTAINERS" ]]
    [[ $(D inspect -f '{{.State.Running}} {{.HostConfig.NetworkMode}}' npm-improved) == 'true host' ]]
}
(cd "$WORK/dist"; sha256sum -c npm-improved-v1.8.3-SHA256SUMS.txt)
echo '=== Starting isolated overlay2 qualification daemon ==='
if ! docker image inspect "$DIND" >/dev/null 2>&1; then docker pull "$DIND"; fi
# Python and GNU tar exist only in the disposable qualification daemon;
# the migration script must execute inside this namespace, not on the host.
mkdir -p "$WORK/lab"
printf 'FROM %s\nRUN apk add --no-cache python3 tar\n' "$DIND" > "$WORK/lab/Dockerfile"
docker build --pull=false -t "$TEST_IMAGE" "$WORK/lab"
LAB=$(docker run -d --name "npmi-183-runtime-test-${BASHPID}" --privileged --network none \
    -e DOCKER_TLS_CERTDIR= "$TEST_IMAGE" dockerd --host=unix:///var/run/docker.sock \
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
login() {
    printf '{"identity":"qualification@example.test","secret":"%s"}' "$PASSWORD" |
        DI exec -i npm-improved curl -fsS --max-time 30 -H 'Content-Type: application/json' --data-binary @- http://127.0.0.1:81/api/tokens | value token
}
PASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
reset_lab() {
    local ids
    ids=$(D ps -aq)
    if [[ -n "$ids" ]]; then
        mapfile -t containers <<< "$ids"
        D rm -fv "${containers[@]}" >/dev/null
    fi
    L rm -rf /opt/npm-improved /opt/npm-improved-legacy-test
}
if [[ "$SCOPE" == all ]]; then
L mkdir -p /opt/npm-improved/data /opt/npm-improved/letsencrypt
L chmod 0700 /opt/npm-improved
docker cp "$SOURCE/deploy/compose.yaml" "$LAB:/opt/npm-improved/compose.yaml"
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
echo 'PASS: Automatic rollback and recovery of modified persistent data'

db_nickname() {
    D exec npm-improved node --input-type=module -e '
        import db from "/app/db.js";
        try {
          const row=await db()("user").where({email:"qualification@example.test"}).first();
          if(!row)process.exitCode=1;else console.log("NPMI_NICKNAME="+row.nickname);
        } finally {await db().destroy();}
    ' | sed -n 's/^NPMI_NICKNAME=//p'
}
for mode in mysql postgres; do
    echo "=== Runtime qualification: $mode ==="
    reset_lab
    EXPECTED_CONTAINERS=2
    if [[ "$mode" == mysql ]]; then dbimage=mariadb:11; else dbimage=postgres:17; fi
    docker pull --platform linux/amd64 "$dbimage"
    docker image inspect "$dbimage" -f 'Qualification database image: {{.Id}}'
    docker save "$dbimage" | DI load
    L mkdir -p /opt/npm-improved/data /opt/npm-improved/letsencrypt
    L chmod 0700 /opt/npm-improved
    docker cp "$SOURCE/deploy/compose.$mode.yaml" "$LAB:/opt/npm-improved/compose.yaml"
    DBPASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
    printf '%s\n' "NPM_IMAGE=$IMAGE" 'ADMIN_PORT=81' 'DISABLE_IPV6=true' \
      'INITIAL_ADMIN_EMAIL=qualification@example.test' "INITIAL_ADMIN_PASSWORD=$PASSWORD" \
      "MYSQL_PASSWORD=$DBPASSWORD" "MYSQL_ROOT_PASSWORD=$DBPASSWORD" "POSTGRES_PASSWORD=$DBPASSWORD" |
        docker exec -i "$LAB" sh -c 'umask 077; cat > /opt/npm-improved/.env'
    D compose "${C[@]}" up -d --no-build --pull never
    wait_ready
    assert_single
    TOKEN=$(login)
    BEFORE=$(db_nickname)
    [[ -n "$BEFORE" ]]
    OLD=$(D inspect -f '{{.Id}}' npm-improved)
    api POST version/update/restart "{\"password\":\"$PASSWORD\"}" >/dev/null
    wait_outcome completed
    wait_ready
    assert_single
    NEW=$(D inspect -f '{{.Id}}' npm-improved)
    [[ "$NEW" != "$OLD" && $(db_nickname) == "$BEFORE" ]]
    TOKEN=$(login)
    OLD="$NEW"
    (
        deadline=$((SECONDS+300))
        while (( SECONDS < deadline )); do
            row=$(D inspect -f '{{.Id}} {{.State.Running}}' npm-improved 2>/dev/null || true)
            read -r cid running <<< "$row" || true
            if [[ -n "${cid:-}" && "$cid" != "$OLD" && "${running:-}" == true ]]; then
                D exec "$cid" node --input-type=module -e '
                    import db from "/app/db.js";
                    try {
                        const n=await db()("user").where({email:"qualification@example.test"}).update({nickname:"rollback-injected"});
                        if(n!==1)process.exitCode=1;
                    } finally {await db().destroy();}
                '
                D kill "$cid" >/dev/null
                exit 0
            fi
            sleep 0.2
        done
        exit 1
    ) &
    WATCH=$!
    api POST version/update/restart "{\"password\":\"$PASSWORD\"}" >/dev/null
    wait "$WATCH"; WATCH=""
    wait_outcome rolled_back
    wait_ready
    assert_single
    [[ $(D inspect -f '{{.Id}}' npm-improved) == "$OLD" ]]
    [[ $(db_nickname) == "$BEFORE" ]]
    TOKEN=$(login)
    echo "PASS: $mode replacement and actual database row rollback"
done

else
    echo '=== Legacy-only qualification: previously passed runtime checks are not repeated ==='
    for dbimage in mariadb:11 postgres:17; do
        if ! docker image inspect "$dbimage" >/dev/null 2>&1; then
            docker pull --platform linux/amd64 "$dbimage"
        fi
        [[ $(docker image inspect -f '{{.Architecture}}' "$dbimage") == amd64 ]]
        docker image inspect "$dbimage" -f 'Legacy fixture database image: {{.Id}}'
        docker save "$dbimage" | DI load
    done
fi

# Exercise the release transition using immutable, verified older images.
# Only the release resolver is substituted in this isolated pre-publication
# test. The production transition always resolves the published release.
reset_lab
EXPECTED_CONTAINERS=1
for fixture in v1.4.0:sqlite v1.8.2:sqlite v1.4.0:mysql v1.4.0:postgres v1.8.2:external-mysql v1.8.2:external-postgres; do
    oldversion="${fixture%:*}"
    mode="${fixture#*:}"
    case "$oldversion" in
      v1.4.0)
        revision=4b27df377aab097fef84cf1c32f609c475249b77
        digest=03deccad0874b8938f4218f0550ac60a6d4b15f04df8822f37de678daf957a04
        composefile=compose.yaml ;;
      v1.8.2)
        revision=cc20b759940a9a4c70b1e2bcb548e81bba0f9e43
        digest=6fca7692e3e392c28072d1f3c5799e2642fb16b42c921fed5e57644642c8143a
        composefile=deploy/compose.yaml ;;
    esac
    reset_lab
    EXPECTED_CONTAINERS=1
    if [[ "$mode" == mysql || "$mode" == postgres ]]; then
        EXPECTED_CONTAINERS=2
        composefile="compose.$mode.yaml"
    elif [[ "$mode" == external-* ]]; then
        EXPECTED_CONTAINERS=2
    fi
    oldarchive="$WORK/npm-improved-$oldversion-linux-amd64.tar.gz"
    if [[ ! -f "$oldarchive" ]]; then
        curl -fL --retry 3 "https://github.com/gigabytegrove/npm-improved/releases/download/$oldversion/$(basename "$oldarchive")" -o "$oldarchive"
    fi
    printf '%s  %s\n' "$digest" "$oldarchive" | sha256sum -c -
    DI load < "$oldarchive"
    oldimage="ghcr.io/gigabytegrove/npm-improved:$oldversion"
    # Exact historical release asset is verified by its published SHA-256.
    # Independently check tag and platform, and report the revision label
    # without requiring historical packaging to use the release target SHA.
    python3 - "$oldarchive" "$oldimage" <<'PY'
import json, sys, tarfile
archive, expected = sys.argv[1:]
with tarfile.open(archive, "r:gz") as tar:
    manifest = json.load(tar.extractfile("manifest.json"))
    assert len(manifest) == 1, "Expected one historical image"
    entry = manifest[0]
    assert entry["RepoTags"] == [expected], entry["RepoTags"]
    config = json.load(tar.extractfile(entry["Config"]))
    assert (config["os"], config["architecture"]) == ("linux", "amd64")
    print("Verified historical image tag and architecture:", expected)
PY
    [[ $(D image inspect -f '{{.Os}}/{{.Architecture}}' "$oldimage") == linux/amd64 ]]
    D image inspect -f 'Historical image ID: {{.Id}}; revision label: {{index .Config.Labels "org.opencontainers.image.revision"}}' "$oldimage"
    echo "Verified release source for Compose fixture: $revision"
    legacy=/opt/npm-improved-legacy-test
    L mkdir -p "$legacy/data" "$legacy/letsencrypt"
    git -C "$SOURCE" show "$revision:$composefile" > "$WORK/lab/legacy-compose.yaml"
    docker cp "$WORK/lab/legacy-compose.yaml" "$LAB:$legacy/compose.yaml"
    DBPASSWORD=$(python3 -c 'import secrets; print(secrets.token_hex(24))')
    printf '%s\n' "NPM_IMAGE=$oldimage" "NPM_HOST_PROJECT_DIR=$legacy" 'ADMIN_PORT=81' 'DISABLE_IPV6=true' \
      'INITIAL_ADMIN_EMAIL=qualification@example.test' "INITIAL_ADMIN_PASSWORD=$PASSWORD" \
      "MYSQL_PASSWORD=$DBPASSWORD" "MYSQL_ROOT_PASSWORD=$DBPASSWORD" "POSTGRES_PASSWORD=$DBPASSWORD" |
        docker exec -i "$LAB" sh -c "umask 077; cat > $legacy/.env"
    LEGACY_COMPOSE=(--project-directory "$legacy" -p npmi-legacy --env-file "$legacy/.env" -f "$legacy/compose.yaml")
    if [[ "$mode" == external-* ]]; then
        # Existing external database, outside the application's Compose project.
        if [[ "$mode" == external-mysql ]]; then
            D run -d --name npmi-external-db --network host \
                -e MARIADB_DATABASE=npm -e MARIADB_USER=npm \
                -e "MARIADB_PASSWORD=$DBPASSWORD" -e "MARIADB_ROOT_PASSWORD=$DBPASSWORD" \
                --health-cmd 'healthcheck.sh --connect --innodb_initialized' mariadb:11 >/dev/null
        else
            D run -d --name npmi-external-db --network host \
                -e POSTGRES_DB=npm -e POSTGRES_USER=npm -e "POSTGRES_PASSWORD=$DBPASSWORD" \
                --health-cmd 'pg_isready -U npm -d npm' postgres:17 >/dev/null
        fi
        healthy=0
        for ((n=0;n<120;n++)); do
            if [[ $(D inspect -f '{{.State.Health.Status}}' npmi-external-db) == healthy ]]; then healthy=1; break; fi
            sleep 2
        done
        (( healthy ))
        D compose "${LEGACY_COMPOSE[@]}" config --format json |
            docker exec -i "$LAB" python3 -c '
import json,sys,os
from pathlib import Path
p=Path(sys.argv[1]); mode=sys.argv[2]
doc=json.load(sys.stdin)
secret=next(s.split("=",1)[1] for s in (p.parent/".env").read_text().splitlines() if s.startswith("MYSQL_PASSWORD="))
prefix="DB_MYSQL_" if mode=="external-mysql" else "DB_POSTGRES_"
doc["services"]["app"]["environment"].update({prefix+"HOST":"127.0.0.1",prefix+"NAME":"npm",prefix+"USER":"npm",prefix+"PASSWORD":secret,prefix+"PORT":"3306" if mode=="external-mysql" else "5432"})
p.write_text(json.dumps(doc));os.chmod(p,0o600)
' "$legacy/compose.yaml" "$mode"
    fi
    D compose "${LEGACY_COMPOSE[@]}" up -d --no-build --pull never --wait --wait-timeout 300
    oldid=$(D ps -q --filter label=com.docker.compose.project=npmi-legacy --filter label=com.docker.compose.service=app)
    [[ -n "$oldid" ]]
    # Simulate the abandoned legacy request that previously blocked migration.
    L sh -c "printf '{\"state\":\"preflight\"}\n' > $legacy/data/update-status.json; printf '{}\n' > $legacy/data/host-update-request.json; printf 'legacy-data\n' > $legacy/data/.qualification-marker"
    # Use the actual host transition code, not a second migration algorithm.
    # Stream the checksum-verified migration artifact into Python. No
    # /tmp file or earlier docker cp must survive a legacy container startup.
    transition="$WORK/dist/npm-improved-v1.8.3-transition.py"
    transition_hash=$(sha256sum "$transition" | cut -d ' ' -f 1)
    cmp "${NPMI_TRANSITION_SOURCE:-$SOURCE/scripts/transition-to-embedded.py}" "$transition"
    docker exec -i "$LAB" python3 -c '
import hashlib, sys, types
source = sys.stdin.buffer.read()
if hashlib.sha256(source).hexdigest() != sys.argv[3]:
    raise RuntimeError("Migration artifact transfer checksum mismatch")
module = types.ModuleType("transition")
sys.modules[module.__name__] = module
exec(compile(source, "transition-to-embedded.py", "exec"), module.__dict__)
module.resolve_release = lambda: sys.argv[2]
module.migrate(sys.argv[1])
' "$oldid" "$IMAGE" "$transition_hash" < "$transition"
    wait_ready
    assert_single
    [[ $(L cat /opt/npm-improved/data/.qualification-marker) == legacy-data ]]
    [[ $(L test ! -e /opt/npm-improved/data/host-update-request.json && echo yes) == yes ]]
    [[ $(L test ! -e "$legacy" && echo yes) == yes ]]
    TOKEN=$(login)
    echo "PASS: $fixture legacy data, database, authentication, canonical path and stale updater transition"
done

PASSED=1
if [[ "$SCOPE" == legacy ]]; then
    echo 'NPMI 1.8.3 AMD64 LEGACY QUALIFICATION PASSED (six deployment fixtures)'
else
    echo 'NPMI 1.8.3 AMD64 RUNTIME QUALIFICATION PASSED (SQLite, MySQL/MariaDB, PostgreSQL and six legacy deployment fixtures)'
fi
