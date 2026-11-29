#!/usr/bin/env bash
# Local release qualification only. No GitHub Actions, no live proxy changes.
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
TAG=v1.8.2
BASE=v1.4.0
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
[[ $(gh api "repos/$REPO/releases/latest" --jq .tag_name) == v1.8.0 ]]
if gh release view "$TAG" -R "$REPO" >/dev/null 2>&1; then
  echo "$TAG already exists. Refusing to overwrite a release." >&2; exit 1
fi
ROOT="${NPMI_BUILD_ROOT:-/root/npm-improved-build}"
mkdir -p "$ROOT/cache/$BASE" "$ROOT/tmp"
exec 9>"$ROOT/cache/.release.lock"
flock -n 9 || { echo "Another release process owns $ROOT/cache/.release.lock" >&2; exit 1; }
if [[ -n "${NPMI_RESUME_WORK:-}" ]]; then
  WORK="$(realpath -e "$NPMI_RESUME_WORK")"
  [[ "$WORK" == "$(realpath -e "$ROOT/tmp")"/npmi-182.* && -d "$WORK/dist" && -d "$WORK/candidate-oci" ]]
  [[ ! -L "$WORK/dist" && ! -L "$WORK/candidate-oci" && ! -L "$WORK/logs" ]]
  grep -Fxq "SOURCE=$PIN" "$WORK/logs/publisher.log"
else
  WORK="$(mktemp -d "$ROOT/tmp/npmi-182.XXXXXXXX")"
fi
mkdir -p "$WORK/dist" "$WORK/oci" "$WORK/logs"
exec > >(tee -a "$WORK/logs/publisher.log") 2>&1
trap 'printf "FAILED publisher line %s: %s; retained build: %s\\n" "$LINENO" "$BASH_COMMAND" "$WORK" >&2' ERR
echo "SOURCE=$PIN"
echo "WORK=$WORK"
export PYTHONPYCACHEPREFIX="$WORK/python-cache"
cd "$SOURCE"
python3 -m unittest discover -s scripts -p 'test_host_updater*.py' -v
(cd scripts/ci && python3 -m unittest test_docker_release_to_oci.py -v)
bash -n scripts/install-host-updater
sh -n scripts/update-handoff.sh
source "$TOOLS/scripts/release/select-builder.sh"
source "$TOOLS/scripts/release/qualify-image.sh"
bash "$TOOLS/scripts/release/test-select-builder.sh"
bash "$TOOLS/scripts/release/test-qualify-image.sh"
if [[ -z "${NPMI_RESUME_WORK:-}" ]]; then
CACHE="$ROOT/cache/$BASE"
cat >"$WORK/base.sha256" <<'SUMS'
03deccad0874b8938f4218f0550ac60a6d4b15f04df8822f37de678daf957a04  npm-improved-v1.4.0-linux-amd64.tar.gz
4d4c9ffc17af573b7fdf951409fb0d39aca4a4659cce1b91f09fc5aadd421d2d  npm-improved-v1.4.0-linux-arm64.tar.gz
SUMS
for arch in amd64 arm64; do
  asset="npm-improved-$BASE-linux-$arch.tar.gz"
  if ! (cd "$CACHE"; grep "  $asset$" "$WORK/base.sha256" | sha256sum -c -); then
    gh release download "$BASE" -R "$REPO" -p "$asset" -D "$WORK"
    (cd "$WORK"; grep "  $asset$" "$WORK/base.sha256" | sha256sum -c -)
    mv "$WORK/$asset" "$CACHE/$asset"
  fi
done
(cd "$CACHE"; sha256sum -c "$WORK/base.sha256")
python3 scripts/ci/docker-release-to-oci.py "$CACHE" "$WORK/oci" "$BASE"
BUILDER="$(select_npmi_builder "$WORK")"
docker buildx inspect "$BUILDER" --bootstrap
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
fi
if [[ -n "${NPMI_RESUME_WORK:-}" ]]; then
  BUILDER="$(select_npmi_builder "$WORK")"
  docker buildx inspect "$BUILDER" --bootstrap
fi
# Build directly from fixed base archives. No v1.8.x image is used as FROM.
for arch in amd64 arm64; do
  archive="$WORK/dist/npm-improved-$TAG-linux-$arch.tar.gz"
  if [[ -z "${NPMI_RESUME_WORK:-}" ]]; then
  docker buildx build --builder "$BUILDER" --progress plain \
    --platform "linux/$arch" \
    --build-arg BASE_IMAGE=npmi_base \
    --build-context "npmi_base=oci-layout://$WORK/oci:$arch" \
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
    assert labels["org.opencontainers.image.version"] == "1.8.2"
    assert labels["io.gigabytegrove.npmi.deployment"] == "single-container-host"
    layers = len(config["rootfs"]["diff_ids"])
    assert 0 < layers <= 100 and layers == len(entry["Layers"]), layers
    print(f"PASS: {arch}, {layers} filesystem layers, one image")
PY
  # Load the exact verified archive again on resume. Docker's inspected ID
  # is not assumed to be the raw archive config digest (image stores differ).
  docker load -i "$archive"
  [[ "$(docker image inspect --format '{{.Architecture}}' "$IMAGE:$TAG")" == "$arch" ]]
  [[ "$(docker image inspect --format '{{len .RootFS.Layers}}' "$IMAGE:$TAG")" -le 100 ]]
  [[ "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$IMAGE:$TAG")" == "$PIN" ]]
  [[ "$(docker image inspect --format '{{index .Config.Labels "io.gigabytegrove.npmi.deployment"}}' "$IMAGE:$TAG")" == single-container-host ]]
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
testname="npmi-182-qualify-$$"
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
cleanup_test
trap - EXIT
# Preserve the existing updater bundle member list for 1.8.0 compatibility.
# The legacy overlay is retained solely for rollback of existing installations.
bundle="$WORK/dist/npm-improved-$TAG-host-updater.tar.gz"
tar -czf "$bundle" scripts/install-host-updater scripts/host-update-dispatch.py \
  scripts/host-update-maintenance.py scripts/update-handoff.sh .version compose.firewall.yaml
(cd "$WORK/dist"; sha256sum npm-improved-"$TAG"-*.tar.gz >"npm-improved-$TAG-SHA256SUMS.txt"; sha256sum -c "npm-improved-$TAG-SHA256SUMS.txt")
# Upload only version-specific candidate images; latest and public stable
# release remain unchanged until the existing secondary installation qualifies.
for arch in amd64 arm64; do docker push "$IMAGE:$TAG-$arch"; done
docker buildx imagetools create --tag "$IMAGE:$TAG" "$IMAGE:$TAG-amd64" "$IMAGE:$TAG-arm64"
docker buildx imagetools inspect "$IMAGE:$TAG"
gh release create "$TAG" -R "$REPO" --target "$PIN" --draft \
  --title "NPM Improved $TAG — Single-container host networking" \
  --notes-file "$SOURCE/docs/release-v1.8.2.md" "$WORK/dist/"*
[[ $(gh api "repos/$REPO/releases/latest" --jq .tag_name) == v1.8.0 ]]
printf '\nPASS: Both archives qualified and candidate staged. No stable release promoted.\n'
printf 'WORK=%s\nSOURCE=%s\n' "$WORK" "$PIN"
