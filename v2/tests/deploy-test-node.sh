#!/usr/bin/env bash
# Fresh, disposable Linux test node. Never upgrades or migrates existing storage.
set +x
set -Eeuo pipefail
unset PYTHONOPTIMIZE password confirmation
umask 077
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
[[ $EUID == 0 && $(uname -s) == Linux ]] || { echo 'Run as root on a disposable Linux Docker host.' >&2; exit 1; }
for tool in git docker python3 curl openssl tar tee awk; do command -v "$tool" >/dev/null || { echo "Missing prerequisite: $tool" >&2; exit 1; }; done
[[ -t 0 ]] || { echo 'Interactive terminal required for protected password entry.' >&2; exit 1; }
[[ -z $(git status --porcelain --untracked-files=all) ]] || { echo 'Clean source checkout required.' >&2; exit 1; }
commit=$(git rev-parse HEAD)
[[ $commit =~ ^[0-9a-f]{40}$ ]]
# Force the local rootful daemon; never inherit a remote context or builder.
unset DOCKER_HOST DOCKER_CONTEXT BUILDX_BUILDER DOCKER_DEFAULT_PLATFORM
D=(docker --host unix:///var/run/docker.sock)
[[ $("${D[@]}" info --format '{{.OSType}}') == linux ]]
"${D[@]}" compose version
"${D[@]}" buildx version
work=$(mktemp -d /var/tmp/npmi-test.XXXXXXXX)
project="npmi-test-${work##*.}"
project=${project,,}
source_dir="$work/source"
root="$work/data"
mkdir -m 700 "$source_dir" "$root"
# Archive tracked source only. Ignored/untracked files cannot enter the image.
git -C "$(git rev-parse --show-toplevel)" archive "$commit" v2 | tar -xf - -C "$source_dir"
manifest="$source_dir/v2/compose.test.yaml"
image="npmi-development:$project"
resolve() {
    local ref=$1 digest
    digest=$("${D[@]}" buildx imagetools inspect "$ref" | awk '$1=="Digest:" && !seen++ {print $2}')
    [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "Cannot resolve immutable manifest: $ref" >&2; return 1; }
    printf '%s@%s' "$ref" "$digest"
}
go_image=$(resolve docker.io/library/golang:1.27.4-trixie)
runtime_image=$(resolve docker.io/library/debian:trixie-slim)
cat > "$work/compose.env" <<ENV
NPMI_TEST_COMMIT=$commit
NPMI_TEST_NODE=$project
NPMI_TEST_IMAGE=$image
NPMI_TEST_SOURCE=$source_dir/v2
NPMI_TEST_ROOT=$root
NPMI_TEST_ADMIN=admin
NPMI_TEST_GO_IMAGE=$go_image
NPMI_TEST_RUNTIME_IMAGE=$runtime_image
NPMI_TEST_NGINX_VERSION=1.26.3-3+deb13u11
ENV
# Explicit env file values must not be overridden by a parent shell.
for key in COMMIT NODE IMAGE SOURCE ROOT ADMIN GO_IMAGE RUNTIME_IMAGE NGINX_VERSION; do unset "NPMI_TEST_$key"; done
C=("${D[@]}" compose --env-file "$work/compose.env" -p "$project" -f "$manifest")
started=0
cleanup() {
    local rc=$?
    unset password confirmation
    if ((rc)); then
        if ((started)); then
            "${C[@]}" logs --no-color > "$work/runtime.log" 2>&1 || true
            "${C[@]}" stop || true
        fi
        printf 'FAILED (exit %s); source, data and evidence preserved at %s\n' "$rc" "$work" >&2
    fi
}
trap cleanup EXIT
printf 'Test-node workspace: %s\nSource: %s\n' "$work" "$commit"
"${C[@]}" config --quiet
"${C[@]}" --progress plain build --no-cache 2>&1 | tee "$work/build.log"
image_id=$("${D[@]}" image inspect "$image" --format '{{.Id}}')
[[ $image_id =~ ^sha256:[0-9a-f]{64}$ ]]
[[ $("${D[@]}" image inspect "$image" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}') == "$commit" ]]
printf '%s\n' "$image_id" > "$work/image-id.txt"
# Refuse a port conflict rather than stopping another service.
python3 - <<'PY'
import socket
with socket.socket() as a, socket.socket() as b:
    a.bind(('127.0.0.1', 18080))
    b.bind(('127.0.0.1', 18081))
PY
printf 'Build and executable qualification passed. Initialize a NEW test node.\n'
read -r -s -p 'New admin password (at least 12 UTF-8 bytes): ' password; printf '\n'
read -r -s -p 'Repeat password: ' confirmation; printf '\n'
[[ $password == "$confirmation" ]] || { echo 'Passwords differ.' >&2; exit 1; }
unset confirmation
printf '%s' "$password" | "${C[@]}" run --no-deps --no-build --rm -T npmi setup-test-node
unset password
[[ $("${D[@]}" image inspect "$image" --format '{{.Id}}') == "$image_id" ]]
started=1
"${C[@]}" up -d --no-build --pull never
ready=0
for ((i=0;i<60;i++)); do
    if [[ -f "$root/admin-bootstrap.pem" ]] && \
        openssl x509 -in "$root/admin-bootstrap.pem" -out "$work/admin-cert.pem" 2>/dev/null && \
        curl --noproxy '*' --silent --fail --connect-timeout 2 --max-time 3 --cacert "$work/admin-cert.pem" \
          https://127.0.0.1:18081/healthz > "$work/health.json" && \
        python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); assert d["configuration"]=="verified" and d["database"]=="reachable" and d["nginx_process"]["state"]=="running"' "$work/health.json"; then
        ready=1; break
    fi
    sleep 1
done
((ready)) || { echo 'Container failed verified readiness.' >&2; exit 1; }
"${C[@]}" ps
"${C[@]}" exec -T npmi cat /usr/local/share/npmi-test-packages.txt > "$work/runtime-packages.txt"
printf 'PASS: isolated test container ready, %s\n' "$commit" | tee "$work/PASS"
printf 'Admin API: https://127.0.0.1:18081\nTraffic: http://127.0.0.1:18080\nEvidence: %s\n' "$work"
printf 'Manage/stop with:'; printf ' %q' "${C[@]}"; printf ' stop\n'
