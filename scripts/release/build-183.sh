#!/usr/bin/env bash
# Local build and qualification only. No GitHub Actions, no live proxy changes.
# Never publish a partial architecture release.
set -Eeuo pipefail
umask 077
trap 'printf "FAILED publisher line %s: %s\\n" "$LINENO" "$BASH_COMMAND" >&2' ERR
export PYTHONDONTWRITEBYTECODE=1
# Python unit tests can leave untracked bytecode in the source checkout.
# Allow only that generated artifact; reject every other dirty path.
check_source_clean() {
  python3 - "$1" <<'PY'
import pathlib, subprocess, sys
root = sys.argv[1]
entries = subprocess.check_output(
    ["git", "-C", root, "status", "--porcelain", "--untracked-files=all", "--no-renames", "-z"]
).split(b"\0")
bad = []
for entry in filter(None, entries):
    status, name = entry[:2], entry[3:]
    path = pathlib.PurePosixPath(name.decode("utf-8", "surrogateescape"))
    if (status == b"??" and path.parts[0] == "scripts"
            and path.parent.name == "__pycache__" and path.suffix == ".pyc"):
        print(f"Ignoring generated Python bytecode: {path}")
    else:
        bad.append(entry)
if bad:
    for entry in bad:
        print(f"Unexpected checkout change in {root}: {entry!r}", file=sys.stderr)
    raise SystemExit(1)
PY
}
REPO=gigabytegrove/npm-improved
IMAGE=ghcr.io/gigabytegrove/npm-improved
TAG=v1.8.3
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
TOOLS="$SOURCE"
SOURCE="${NPMI_RUNTIME_SOURCE:-$TOOLS}"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
if [[ "$SOURCE" != "$TOOLS" ]]; then
  git -C "$TOOLS" merge-base --is-ancestor "$PIN" HEAD
  while IFS= read -r path; do
    case "$path" in scripts/release/*) ;; *) echo "Runtime source changed: $path" >&2; exit 1;; esac
  done < <(git -C "$TOOLS" diff --name-only "$PIN" HEAD)
fi
check_source_clean "$TOOLS"
[[ $(id -u) == 0 && $(hostname -s) == dockeradm && $(uname -m) == x86_64 ]]
[[ $(cat "$SOURCE/.version") == "${TAG#v}" ]]
check_source_clean "$SOURCE"
for cmd in gh git docker python3 sha256sum gzip flock awk; do command -v "$cmd" >/dev/null; done
docker info >/dev/null
gh auth status -h github.com >/dev/null
[[ $(gh api "repos/$REPO/releases/latest" --jq .tag_name) == v1.8.2 ]]
if gh release view "$TAG" -R "$REPO" >/dev/null 2>&1; then
  echo "$TAG already exists. Refusing to overwrite a release." >&2; exit 1
fi
ROOT="${NPMI_BUILD_ROOT:-/root/npm-improved-build}"
mkdir -p "$ROOT/cache" "$ROOT/tmp"
exec 9>"$ROOT/cache/.release.lock"
flock -n 9 || { echo "Another release process owns $ROOT/cache/.release.lock" >&2; exit 1; }
if [[ -n "${NPMI_RESUME_WORK:-}" ]]; then
  WORK="$(realpath -e "$NPMI_RESUME_WORK")"
  [[ "$WORK" == "$(realpath -e "$ROOT/tmp")"/npmi-183.* && -d "$WORK/dist" && -d "$WORK/candidate-oci" ]]
  [[ ! -L "$WORK/dist" && ! -L "$WORK/candidate-oci" && ! -L "$WORK/logs" ]]
  grep -Fxq "SOURCE=$PIN" "$WORK/logs/publisher.log"
else
  WORK="$(mktemp -d "$ROOT/tmp/npmi-183.XXXXXXXX")"
fi
mkdir -p "$WORK/dist" "$WORK/logs"
exec > >(tee -a "$WORK/logs/publisher.log") 2>&1
trap 'printf "FAILED publisher line %s: %s; retained build: %s\\n" "$LINENO" "$BASH_COMMAND" "$WORK" >&2' ERR
echo "SOURCE=$PIN"
echo "WORK=$WORK"
export PYTHONPYCACHEPREFIX="$WORK/python-cache"
cd "$SOURCE"
python3 -m unittest discover -s scripts -p 'test_transition_to_embedded.py' -v
python3 -m unittest discover -s scripts -p 'test_host_updater*.py' -v
(cd scripts/ci && python3 -m unittest test_docker_release_to_oci.py -v)
bash -n scripts/install-host-updater
sh -n scripts/update-handoff.sh
source "$TOOLS/scripts/release/select-builder.sh"
source "$TOOLS/scripts/release/qualify-183-image.sh"
bash "$TOOLS/scripts/release/test-select-builder.sh"
bash "$TOOLS/scripts/release/test-qualify-image.sh"
# Preserve the Certbot versions from the already compiled, checksum-verified
# candidate; this only inventories its dependencies, not its filesystem.
# No prior NPMi image is used as a build base.
if [[ -z "${NPMI_RESUME_WORK:-}" ]]; then
  REFERENCE="${NPMI_CERTBOT_REFERENCE:-ghcr.io/gigabytegrove/npm-improved:v1.8.3-amd64}"
  [[ "$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$REFERENCE")" == 915eef48164d5eb8c581456c8abf646f39719dac ]]
  mkdir -p "$WORK/certbot"
  docker run --rm --network none --entrypoint /opt/certbot/bin/python "$REFERENCE" \
    -m pip freeze --all --local > "$WORK/certbot/requirements.txt"
  python3 - "$WORK/certbot/requirements.txt" <<'PY'
import pathlib, re, sys
file = pathlib.Path(sys.argv[1])
rows = [line.strip() for line in file.read_text().splitlines() if line.strip()]
assert rows and all(re.fullmatch(r"[A-Za-z0-9_.-]+==[A-Za-z0-9.+!_-]+", row) for row in rows), "Certbot requirements contain unpinned or unsupported entries"
assert any(row.lower().startswith("certbot==") for row in rows), "Certbot version was not captured"
file.write_text("\n".join(sorted(rows, key=str.lower)) + "\n")
print("Preserved Certbot package versions:", len(rows))
PY
  cat "$WORK/certbot/requirements.txt"
fi
test -s "$WORK/certbot/requirements.txt"
BUILDER="$(select_npmi_builder "$WORK")"
docker buildx inspect "$BUILDER" --bootstrap
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# Build directly from upstream NGINX and Node, never an older NPMi image.
for arch in amd64 arm64; do
  archive="$WORK/dist/npm-improved-$TAG-linux-$arch.tar.gz"
  if [[ -z "${NPMI_RESUME_WORK:-}" ]]; then
  docker buildx build --builder "$BUILDER" --progress plain \
    --platform "linux/$arch" \
    --build-context "npmi_certbot=$WORK/certbot" \
    --build-arg "BUILD_VERSION=${TAG#v}" \
    --build-arg "BUILD_COMMIT=$PIN" \
    --build-arg "BUILD_DATE=$DATE" \
    --tag "$IMAGE:$TAG" --provenance=false \
    --output "type=docker,dest=$WORK/$arch.tar" \
    -f docker/Dockerfile .
  gzip -1 <"$WORK/$arch.tar" >"$archive"
  rm "$WORK/$arch.tar"
  fi
  gzip -t "$archive"
  python3 - "$archive" "$IMAGE:$TAG" "$arch" "$PIN" <<'PY'
import json, sys, tarfile
file, image, arch, revision = sys.argv[1:]
with tarfile.open(file, "r:gz") as tar:
    manifest = json.load(tar.extractfile("manifest.json"))
    assert len(manifest) == 1, "Archive must contain exactly one image"
    entry = manifest[0]
    assert entry["RepoTags"] == [image], entry["RepoTags"]
    config = json.load(tar.extractfile(entry["Config"]))
    labels = config["config"]["Labels"]
    assert config["architecture"] == arch and config["os"] == "linux"
    assert labels["org.opencontainers.image.revision"] == revision
    assert labels["org.opencontainers.image.version"] == "1.8.3"
    assert labels["io.gigabytegrove.npmi.deployment"] == "self-contained-host"
    layers = len(config["rootfs"]["diff_ids"])
    assert 0 < layers <= 35 and layers == len(entry["Layers"]), layers
    print(f"PASS: {arch}, {layers} filesystem layers, one image")
PY
  # Load the exact verified archive again on resume. Docker's inspected ID
  # is not assumed to be the raw archive config digest (image stores differ).
  docker load -i "$archive"
  [[ "$(docker image inspect --format '{{.Architecture}}' "$IMAGE:$TAG")" == "$arch" ]]
  [[ "$(docker image inspect --format '{{len .RootFS.Layers}}' "$IMAGE:$TAG")" -le 35 ]]
  [[ "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$IMAGE:$TAG")" == "$PIN" ]]
  [[ "$(docker image inspect --format '{{index .Config.Labels "io.gigabytegrove.npmi.deployment"}}' "$IMAGE:$TAG")" == self-contained-host ]]
  docker image tag "$IMAGE:$TAG" "$IMAGE:$TAG-$arch"
  docker image rm "$IMAGE:$TAG" >/dev/null
  docker image inspect --format 'Loaded {{.Architecture}}: {{.Id}}' "$IMAGE:$TAG-$arch"
done
# Independently run both final image files through the existing OCI test harness.
if [[ -z "${NPMI_RESUME_WORK:-}" ]]; then
  python3 scripts/ci/docker-release-to-oci.py "$WORK/dist" "$WORK/candidate-oci" "$TAG"
fi
# Verify the OCI test input against the original archive config bytes, not
# against a Docker daemon's backend-dependent image ID.
python3 - "$WORK/candidate-oci" "$WORK/dist" "$TAG" <<'PY'
import hashlib, json, pathlib, sys, tarfile
root = pathlib.Path(sys.argv[1])
assets = pathlib.Path(sys.argv[2])
tag = sys.argv[3]
def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()
def read_blob(d):
    data = (root / "blobs" / "sha256" / d["digest"].removeprefix("sha256:")).read_bytes()
    assert len(data) == d["size"], d["digest"]
    assert digest(data) == d["digest"], d["digest"]
    return data
index = json.loads((root / "index.json").read_text())
assert len(index["manifests"]) == 2
seen = set()
for descriptor in index["manifests"]:
    arch = descriptor["platform"]["architecture"]
    assert arch in ("amd64", "arm64") and arch not in seen
    seen.add(arch)
    assert descriptor["annotations"]["org.opencontainers.image.ref.name"] == arch
    manifest = json.loads(read_blob(descriptor))
    config_bytes = read_blob(manifest["config"])
    config = json.loads(config_bytes)
    assert config["architecture"] == arch
    archive = assets / f"npm-improved-{tag}-linux-{arch}.tar.gz"
    with tarfile.open(archive, "r:gz") as tar:
        entry = json.load(tar.extractfile("manifest.json"))[0]
        archive_config = tar.extractfile(entry["Config"]).read()
    assert config_bytes == archive_config, (arch, digest(config_bytes), digest(archive_config))
    print(f"PASS: {arch} OCI configuration matches original archive: {digest(config_bytes)}")
PY
for arch in amd64 arm64; do
  npmi_qualify_oci "$BUILDER" "$arch" "$WORK/candidate-oci" release "$WORK" "${TAG#v}"
done
# A disposable, private network namespace protects dockeradm's real firewall.
# This is startup / nftables qualification, NOT a production host-mode trial.
testname="npmi-183-qualify-$$"
TEST_ROOT="$(mktemp -d "$WORK/startup.XXXXXXXX")"
mkdir -p "$TEST_ROOT/test-data" "$TEST_ROOT/test-certs"
cleanup_test() { docker rm -f "$testname" >/dev/null 2>&1 || true; }
trap cleanup_test EXIT
docker run -d --name "$testname" --network none --cap-add NET_ADMIN \
  -e NPM_DOCKER_NETWORK_MODE=host -e NPM_ADMIN_PORT=81 \
  -e DISABLE_IPV6=true -e DB_SQLITE_FILE=/data/database.sqlite \
  --mount "type=bind,src=$TEST_ROOT/test-data,dst=/data" \
  --mount "type=bind,src=$TEST_ROOT/test-certs,dst=/etc/letsencrypt" \
  "$IMAGE:$TAG-amd64"
healthy=0
for ((i=0;i<90;i++)); do
  if docker exec "$testname" /usr/bin/check-health >/dev/null 2>&1; then healthy=1; break; fi
  if [[ $(docker inspect --format '{{.State.Running}}' "$testname") != true ]]; then break; fi
  sleep 2
done
if (( ! healthy )); then docker logs --tail 150 "$testname"; exit 1; fi
docker exec "$testname" /usr/bin/check-health
docker exec "$testname" sh -c 'nginx -t && nft list tables'
docker exec "$testname" sh -c 'test -x /usr/local/bin/npm-improved-updater && test -x /etc/s6-overlay/s6-rc.d/updater/run'
docker exec "$testname" sh -c 'curl -fsS http://127.0.0.1/ | grep -F "Host not configured"'
cleanup_test
trap - EXIT

# These are local artifacts, not a GitHub or registry release. Keep the
# published stable version unchanged while outstanding architectures and the
# full host-network replacement/legacy migration are being qualified.
install -m 0755 scripts/transition-to-embedded.py "$WORK/dist/npm-improved-$TAG-transition.py"
install -m 0644 "$WORK/certbot/requirements.txt" "$WORK/dist/npm-improved-$TAG-certbot-requirements.txt"
(cd "$WORK/dist"; sha256sum npm-improved-"$TAG"-*.tar.gz npm-improved-"$TAG"-transition.py npm-improved-"$TAG"-certbot-requirements.txt >"npm-improved-$TAG-SHA256SUMS.txt"; sha256sum -c "npm-improved-$TAG-SHA256SUMS.txt")
printf '\nLOCAL BUILD COMPLETE (AMD64 and ARM64 only). No release published.\n'
printf 'SOURCE=%s\nWORK=%s\n' "$PIN" "$WORK"
printf 'Outstanding: ARMv7, ARMv6, i386; real host-network replacement and legacy migration qualification.\n'
