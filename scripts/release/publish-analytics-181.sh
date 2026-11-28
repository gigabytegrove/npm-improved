#!/usr/bin/env bash
# Local dockeradm publication; no hosted CI or proxy host deployment.
set -Eeuo pipefail
umask 077
REPO=gigabytegrove/npm-improved
BASE=v1.8.0
PIN="${1:?Exact release commit required}"
[[ "$PIN" =~ ^[0-9a-f]{40}$ && $(id -u) == 0 && $(hostname -s) == dockeradm && $(uname -m) == x86_64 ]]
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
[[ "$(git -C "$SOURCE" rev-parse HEAD)" == "$PIN" && -z "$(git -C "$SOURCE" status --porcelain)" ]]
[[ "$(cat "$SOURCE/.version")" == 1.8.1 ]]
for cmd in gh git docker python3 sha256sum gzip tar flock awk; do command -v "$cmd" >/dev/null; done
docker info >/dev/null
docker buildx version >/dev/null
gh auth status -h github.com >/dev/null
[[ "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" == "$BASE" ]]
ROOT="${NPMI_BUILD_ROOT:-/root/npm-improved-build}"
mkdir -p "$ROOT/cache" "$ROOT/tmp"
exec 9>"$ROOT/cache/.release.lock"
flock -n 9
WORK="$(mktemp -d "$ROOT/tmp/npmi-181.XXXXXXXX")"
mkdir -p "$WORK/dist" "$WORK/oci" "$WORK/logs"
exec > >(tee -a "$WORK/logs/publisher.log") 2>&1
trap 'echo "Publication stopped at line $LINENO. Work retained: $WORK" >&2' ERR
echo "Release work: $WORK"
[[ $(df -B1 --output=avail "$WORK" | tail -n1 | tr -d ' ') -ge $((24*1024*1024*1024)) ]] || { echo "Need at least 24 GiB free for three channels and both architectures"; exit 1; }
TAGS=(v1.8.1 v1.8.1-beta.1 v1.8.1-rc.1)
for TAG in "${TAGS[@]}"; do
  if gh release view "$TAG" -R "$REPO" >/dev/null 2>&1; then echo "Existing release: $TAG"; exit 1; fi
  [[ -z "$(git -C "$SOURCE" ls-remote --tags origin "refs/tags/$TAG")" ]]
  for COMPONENT in npm-improved npm-improved-firewall; do
    if docker image inspect "ghcr.io/gigabytegrove/$COMPONENT:$TAG" >/dev/null 2>&1; then echo "Existing local release image $COMPONENT:$TAG"; exit 1; fi
    for ARCH in amd64 arm64; do
      if docker image inspect "ghcr.io/gigabytegrove/$COMPONENT:$TAG-$ARCH" >/dev/null 2>&1; then echo "Existing local architecture tag $COMPONENT:$TAG-$ARCH"; exit 1; fi
    done
  done
done
echo '=== Local updater and archive regression tests ==='
(cd "$SOURCE" && python3 -m unittest discover -s scripts -p 'test_host_updater*.py' -v)
(cd "$SOURCE/scripts/ci" && python3 -m unittest test_docker_release_to_oci.py -v)
bash -n "$SOURCE/scripts/install-host-updater"
sh -n "$SOURCE/scripts/update-handoff.sh"
BASE_CACHE="$ROOT/cache/$BASE"
mkdir -p "$BASE_CACHE"
SUM="npm-improved-$BASE-SHA256SUMS.txt"
verify_base() (
  cd "$1"
  for ARCH in amd64 arm64; do
    ASSET="npm-improved-$BASE-linux-$ARCH.tar.gz"
    [[ -s "$SUM" && -s "$ASSET" ]] || exit 1
    awk -v a="$ASSET" '$2==a {print;n++} END{if(n!=1)exit 1}' "$SUM" | sha256sum -c - || exit 1
  done
)
if ! verify_base "$BASE_CACHE"; then
  mkdir -p "$WORK/base"
  gh release download "$BASE" -R "$REPO" -D "$WORK/base" -p "$SUM" -p "npm-improved-$BASE-linux-amd64.tar.gz" -p "npm-improved-$BASE-linux-arm64.tar.gz"
  verify_base "$WORK/base"
  mv "$WORK/base/"* "$BASE_CACHE/"
fi
verify_base "$BASE_CACHE"
python3 "$SOURCE/scripts/ci/docker-release-to-oci.py" "$BASE_CACHE" "$WORK/oci" "$BASE"
BUILDER=npm-improved-release
if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
  printf '[worker.oci]\n  max-parallelism = 2\n' > "$WORK/buildkitd.toml"
  docker buildx create --name "$BUILDER" --driver docker-container --driver-opt memory=4g --driver-opt cpu-quota=200000 --buildkitd-config "$WORK/buildkitd.toml" >/dev/null
fi
docker buildx inspect "$BUILDER" | grep -Eiq 'Driver:[[:space:]]+docker-container'
docker buildx inspect "$BUILDER" --bootstrap
DATE="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
# Both architectures and all channels must qualify before publication.
for ARCH in amd64 arm64; do
  FWBASE="ghcr.io/gigabytegrove/npm-improved-firewall:npmi-181-$ARCH-${PIN:0:8}"
  docker buildx build --builder "$BUILDER" --progress plain --platform "linux/$ARCH" -f "$SOURCE/docker/firewall/Dockerfile" -t "$FWBASE" --load "$SOURCE"
  [[ "$(docker image inspect --format '{{.Architecture}}' "$FWBASE")" == "$ARCH" ]]
  for TAG in "${TAGS[@]}"; do
    VERSION="${TAG#v}"
    APP="ghcr.io/gigabytegrove/npm-improved:$TAG"
    FW="ghcr.io/gigabytegrove/npm-improved-firewall:$TAG"
    echo "=== Build and qualify $TAG linux/$ARCH ==="
    docker buildx build --builder "$BUILDER" --progress plain --pull=false \
      --platform "linux/$ARCH" \
      --build-context "npmi_host_base=oci-layout://$WORK/oci:amd64" \
      --build-context "npmi_target_base=oci-layout://$WORK/oci:$ARCH" \
      --build-arg "BUILD_VERSION=$VERSION" --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$DATE" \
      -f "$SOURCE/docker/Dockerfile.analytics-release" -t "$APP" --load "$SOURCE"
    [[ "$(docker image inspect --format '{{.Architecture}}' "$APP")" == "$ARCH" ]]
    [[ "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$APP")" == "$PIN" ]]
    [[ "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$APP")" == "$VERSION" ]]
    docker run --rm --network none --platform "linux/$ARCH" --entrypoint /bin/sh "$APP" -ec '
      cd /app
      test "$(node -p "process.versions.node")" = 24.22.1
      test "$(node -p "require(\"./package.json\").version")" = "$NPM_BUILD_VERSION"
      test -s frontend/index.html
      test -s /usr/local/share/npmi-analytics-qualified
      nginx -v 2>&1 | grep -F "nginx/1.31.8"
      getcap /usr/local/bin/npm-improved-control-plane | grep -F cap_net_bind_service
      node --test test/analytics-*.test.js test/proxy-analytics*.test.js test/node-analytics.test.js test/node-stream-analytics.test.js test/host-traffic-intelligence.test.js
    '
    docker tag "$FWBASE" "$FW"
    ARCHIVE="$WORK/dist/npm-improved-$TAG-linux-$ARCH.tar.gz"
    docker save "$APP" "$FW" | gzip -1 > "$ARCHIVE"
    gzip -t "$ARCHIVE"
    python3 - "$ARCHIVE" "$APP" "$FW" "$ARCH" "$PIN" "$VERSION" <<'PY'
import json, sys, tarfile
file, app, fw, arch, revision, version = sys.argv[1:]
with tarfile.open(file, "r:gz") as tar:
    manifest = json.load(tar.extractfile("manifest.json"))
    for tag in (app, fw):
        matches = [m for m in manifest if tag in m.get("RepoTags", [])]
        assert len(matches) == 1, tag
        cfg = json.load(tar.extractfile(matches[0]["Config"]))
        assert cfg["architecture"] == arch and cfg["os"] == "linux", tag
        if tag == app:
            labels = cfg["config"]["Labels"]
            assert labels["org.opencontainers.image.version"] == version
            assert labels["org.opencontainers.image.revision"] == revision
PY
    docker image rm "$APP" "$FW"
  done
  docker image rm "$FWBASE"
done
for TAG in "${TAGS[@]}"; do
  VERSION="${TAG#v}"
  STAGE="$WORK/updater-$VERSION"
  mkdir -p "$STAGE/scripts"
  cp "$SOURCE/scripts/"{install-host-updater,host-update-dispatch.py,host-update-maintenance.py,update-handoff.sh} "$STAGE/scripts/"
  cp "$SOURCE/compose.firewall.yaml" "$STAGE/"
  printf '%s\n' "$VERSION" > "$STAGE/.version"
  tar -C "$STAGE" -czf "$WORK/dist/npm-improved-$TAG-host-updater.tar.gz" scripts/install-host-updater scripts/host-update-dispatch.py scripts/host-update-maintenance.py scripts/update-handoff.sh .version compose.firewall.yaml
  (cd "$WORK/dist"; sha256sum "npm-improved-$TAG-linux-amd64.tar.gz" "npm-improved-$TAG-linux-arm64.tar.gz" "npm-improved-$TAG-host-updater.tar.gz" > "npm-improved-$TAG-SHA256SUMS.txt"; sha256sum -c "npm-improved-$TAG-SHA256SUMS.txt")
  python3 - "$SOURCE/scripts/host-update-maintenance.py" "$WORK/dist" "$VERSION" <<'PY'
import importlib.util, sys, tempfile
from pathlib import Path
file, directory, version = sys.argv[1:]
spec = importlib.util.spec_from_file_location("maintenance",file)
mod = importlib.util.module_from_spec(spec); spec.loader.exec_module(mod)
base=Path(directory); prefix=f"npm-improved-v{version}"
with tempfile.TemporaryDirectory() as d:
    mod.verify_and_extract(version,(base/f"{prefix}-SHA256SUMS.txt").read_bytes(),(base/f"{prefix}-host-updater.tar.gz").read_bytes(),Path(d))
PY
done
echo '=== All local builds and updater bundles qualified; publish GHCR images ==='
# Uses the build host's existing GHCR credential.
for TAG in "${TAGS[@]}"; do
  for ARCH in amd64 arm64; do
    docker load -i "$WORK/dist/npm-improved-$TAG-linux-$ARCH.tar.gz" >/dev/null
    for COMPONENT in npm-improved npm-improved-firewall; do
      IMG="ghcr.io/gigabytegrove/$COMPONENT"
      docker tag "$IMG:$TAG" "$IMG:$TAG-$ARCH"
      docker push "$IMG:$TAG-$ARCH"
      docker image rm "$IMG:$TAG-$ARCH" "$IMG:$TAG"
    done
  done
  for COMPONENT in npm-improved npm-improved-firewall; do
    IMG="ghcr.io/gigabytegrove/$COMPONENT"
    docker buildx imagetools create -t "$IMG:$TAG" -t "$IMG:${TAG#v}" "$IMG:$TAG-amd64" "$IMG:$TAG-arm64"
    docker buildx imagetools inspect "$IMG:$TAG" | tee "$WORK/logs/$COMPONENT-$TAG-manifest.txt"
    grep -q 'linux/amd64' "$WORK/logs/$COMPONENT-$TAG-manifest.txt"
    grep -q 'linux/arm64' "$WORK/logs/$COMPONENT-$TAG-manifest.txt"
  done
done
echo '=== Stage verified GitHub releases without announcing incomplete assets ==='
for TAG in "${TAGS[@]}"; do
  FLAGS=()
  [[ "$TAG" == v1.8.1 ]] || FLAGS+=(--prerelease)
  gh release create "$TAG" -R "$REPO" --target "$PIN" --draft "${FLAGS[@]}" \
    --title "NPM Improved $TAG — Emergency Performance Update" \
    --notes-file "$SOURCE/.github/release-notes/v1.8.1.md" \
    "$WORK/dist/npm-improved-$TAG-linux-amd64.tar.gz" \
    "$WORK/dist/npm-improved-$TAG-linux-arm64.tar.gz" \
    "$WORK/dist/npm-improved-$TAG-host-updater.tar.gz" \
    "$WORK/dist/npm-improved-$TAG-SHA256SUMS.txt"
  ASSETS="$(gh release view "$TAG" -R "$REPO" --json assets --jq '.assets[].name')"
  for SUFFIX in linux-amd64.tar.gz linux-arm64.tar.gz host-updater.tar.gz SHA256SUMS.txt; do
    grep -Fxq "npm-improved-$TAG-$SUFFIX" <<<"$ASSETS"
  done
done
# Promote registry latest only after all immutable version assets exist.
for COMPONENT in npm-improved npm-improved-firewall; do
  IMG="ghcr.io/gigabytegrove/$COMPONENT"
  docker buildx imagetools create -t "$IMG:latest" "$IMG:v1.8.1"
done
gh release edit v1.8.1 -R "$REPO" --draft=false --latest
for TAG in v1.8.1-beta.1 v1.8.1-rc.1; do
  gh release edit "$TAG" -R "$REPO" --draft=false --prerelease
done
[[ "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" == v1.8.1 ]]
for TAG in "${TAGS[@]}"; do
  gh release view "$TAG" -R "$REPO" --json tagName,isDraft,isPrerelease,url
done
echo "Published all three channels; retained verified artifacts and logs: $WORK"
