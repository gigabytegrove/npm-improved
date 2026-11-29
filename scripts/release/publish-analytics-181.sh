#!/usr/bin/env bash
# Local dockeradm publication; no hosted CI or proxy host deployment.
set -Eeuo pipefail
# v1.8.1 was withdrawn after Docker rejected its image layer depth.
# Do not reuse this publisher or re-promote any v1.8.1 channel.
printf '%s\n' 'WITHDRAWN: v1.8.1 publication is disabled; do not publish or promote these images.' >&2
exit 1
umask 077
REPO=gigabytegrove/npm-improved
BASE=v1.8.0
PIN="${1:?Exact release commit required}"
[[ "$PIN" =~ ^[0-9a-f]{40}$ && $(id -u) == 0 && $(hostname -s) == dockeradm && $(uname -m) == x86_64 ]]
TOOLS="$(cd "$(dirname "$0")/../.." && pwd)"
SOURCE="${NPMI_RUNTIME_SOURCE:-$TOOLS}"
[[ "$(git -C "$SOURCE" rev-parse HEAD)" == "$PIN" && -z "$(git -C "$SOURCE" status --porcelain)" ]]
[[ -z "$(git -C "$TOOLS" status --porcelain)" ]]
# A recovery publisher may use the prior runtime commit, but only release
# tooling (not application source or dependencies) may differ.
if [[ "$(git -C "$TOOLS" rev-parse HEAD)" != "$PIN" ]]; then
  git -C "$TOOLS" cat-file -e "$PIN^{commit}"
  git -C "$TOOLS" merge-base --is-ancestor "$PIN" HEAD
  while IFS= read -r changed; do
    case "$changed" in scripts/release/*|scripts/ci/docker-release-to-oci.py|backend/test/node-analytics.test.js) ;; *) echo "Unexpected runtime source difference: $changed" >&2; exit 1;; esac
  done < <(git -C "$TOOLS" diff --name-only "$PIN" HEAD)
fi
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
if [[ -n "${NPMI_RESUME_WORK:-}" ]]; then
  WORK="$(realpath -e "$NPMI_RESUME_WORK")"
  [[ "$WORK" == "$(realpath -e "$ROOT/tmp")"/npmi-181.* && -d "$WORK/dist" && -d "$WORK/oci" && -d "$WORK/logs" ]]
  [[ ! -L "$WORK/dist" && ! -L "$WORK/oci" && ! -L "$WORK/logs" ]]
  echo "Resuming retained work: $WORK"
else
  WORK="$(mktemp -d "$ROOT/tmp/npmi-181.XXXXXXXX")"
fi
mkdir -p "$WORK/dist" "$WORK/oci" "$WORK/logs"
exec > >(tee -a "$WORK/logs/publisher.log") 2>&1
trap 'echo "Publication stopped at line $LINENO. Work retained: $WORK" >&2' ERR
echo "Release work: $WORK"
FREE=$(df -B1 --output=avail "$WORK" | tail -n1 | tr -d ' ')
RETAINED=$(du -sb "$WORK/dist" "$WORK/oci" | awk '{total+=$1} END {print total+0}')
[[ "$FREE" =~ ^[0-9]+$ && "$RETAINED" =~ ^[0-9]+$ ]]
# Existing archives and verified OCI layers count toward the workspace budget.
(( FREE >= 4*1024*1024*1024 && FREE + RETAINED >= 24*1024*1024*1024 )) || { echo "Insufficient build workspace; retained work has not been removed"; exit 1; }
TAGS=(v1.8.1 v1.8.1-beta.1 v1.8.1-rc.1)
for TAG in "${TAGS[@]}"; do
  if gh release view "$TAG" -R "$REPO" >/dev/null 2>&1; then echo "Existing release: $TAG"; exit 1; fi
  [[ -z "$(git -C "$SOURCE" ls-remote --tags origin "refs/tags/$TAG")" ]]
  for COMPONENT in npm-improved npm-improved-firewall; do
    if docker image inspect "ghcr.io/gigabytegrove/$COMPONENT:$TAG" >/dev/null 2>&1 && [[ -z "${NPMI_RESUME_WORK:-}" ]]; then echo "Existing local release image $COMPONENT:$TAG"; exit 1; fi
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
echo '=== Select and bootstrap isolated NPMi Buildx builder ==='
source "$TOOLS/scripts/release/select-builder.sh"
bash "$TOOLS/scripts/release/test-select-builder.sh"
source "$TOOLS/scripts/release/qualify-image.sh"
bash "$TOOLS/scripts/release/test-qualify-image.sh"
BUILDER="$(select_npmi_builder "$WORK")"
echo "Selected builder: $BUILDER"
docker buildx inspect "$BUILDER" --bootstrap
echo '=== Prepare checksum-verified OCI base contexts ==='
python3 "$TOOLS/scripts/ci/docker-release-to-oci.py" "$BASE_CACHE" "$WORK/oci" "$BASE"
# Validate execution BEFORE building or exporting any additional release images.
# The Docker daemon's binfmt settings are not used for these checks.
for ARCH in amd64 arm64; do
  if ! npmi_qualify_oci "$BUILDER" "$ARCH" "$WORK/oci" preflight "$WORK"; then
    echo "Cannot execute linux/$ARCH inside BuildKit; stopped before additional release builds." >&2
    docker buildx inspect "$BUILDER" >&2 || true
    exit 1
  fi
done
DATE="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
APP_REPO=ghcr.io/gigabytegrove/npm-improved
FW_REPO=ghcr.io/gigabytegrove/npm-improved-firewall
validate_app() {
  local app="$1" arch="$2" version="$3"
  [[ "$(docker image inspect --format '{{.Architecture}}' "$app")" == "$arch" &&
     "$(docker image inspect --format '{{.Os}}' "$app")" == linux &&
     "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$app")" == "$PIN" &&
     "$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$app")" == "$version" ]]
}
verify_archive() {
  local archive="$1" tag="$2" arch="$3" revision="${4:-$PIN}"
  gzip -t "$archive" || return 1
  python3 - "$archive" "$APP_REPO:$tag" "$FW_REPO:$tag" "$arch" "$revision" "${tag#v}" <<'PY'
import json, sys, tarfile
file, app, fw, arch, revision, version = sys.argv[1:]
with tarfile.open(file, "r:gz") as tar:
    manifest = json.load(tar.extractfile("manifest.json"))
    assert len(manifest) == 2, "Expected exactly two image records"
    for tag in (app, fw):
        matches = [m for m in manifest if tag in m.get("RepoTags", [])]
        assert len(matches) == 1, tag
        cfg = json.load(tar.extractfile(matches[0]["Config"]))
        assert cfg["architecture"] == arch and cfg["os"] == "linux", tag
        if tag == app:
            labels = cfg["config"]["Labels"]
            assert labels["org.opencontainers.image.version"] == version
            assert labels["org.opencontainers.image.revision"] == revision
            assert f"NPM_BUILD_VERSION={version}" in cfg["config"]["Env"]
PY
}
ensure_firewall() {
  local arch="$1" base="$FW_REPO:npmi-181-$1-${PIN:0:8}"
  if ! docker image inspect "$base" >/dev/null 2>&1; then
    docker buildx build --builder "$BUILDER" --progress plain --platform "linux/$arch" \
      -f "$SOURCE/docker/firewall/Dockerfile" -t "$base" --load "$SOURCE"
  fi
  [[ "$(docker image inspect --format '{{.Architecture}}' "$base")" == "$arch" &&
     "$(docker image inspect --format '{{.Os}}' "$base")" == linux ]]
}
package_local() {
  local tag="$1" arch="$2" app="$APP_REPO:$1" fw="$FW_REPO:$1" base="$FW_REPO:npmi-181-$2-${PIN:0:8}"
  local archive="$WORK/dist/npm-improved-$tag-linux-$arch.tar.gz"
  validate_app "$app" "$arch" "${tag#v}" || { echo "Unexpected local app image $app; not modified" >&2; return 1; }
  if [[ -e "$archive" ]]; then
    verify_archive "$archive" "$tag" "$arch" || { echo "Invalid retained archive: $archive" >&2; return 1; }
  else
    ensure_firewall "$arch"
    if docker image inspect "$fw" >/dev/null 2>&1; then
      [[ "$(docker image inspect --format '{{.Id}}' "$fw")" == "$(docker image inspect --format '{{.Id}}' "$base")" ]] || { echo "Unexpected existing firewall tag $fw" >&2; return 1; }
    else
      docker tag "$base" "$fw"
    fi
    docker save "$app" "$fw" | gzip -1 > "$archive.partial"
    verify_archive "$archive.partial" "$tag" "$arch"
    mv "$archive.partial" "$archive"
  fi
  echo "Retained verified image archive: $archive"
  # Only remove the exact temporary local application tag after it is packaged.
  # No --force; Docker protects containers using the image.
  if docker image inspect "$fw" >/dev/null 2>&1; then
    [[ "$(docker image inspect --format '{{.Architecture}}' "$fw")" == "$arch" ]] || return 1
    if docker image inspect "$base" >/dev/null 2>&1; then
      [[ "$(docker image inspect --format '{{.Id}}' "$fw")" == "$(docker image inspect --format '{{.Id}}' "$base")" ]] || return 1
    else
      echo "Cannot establish origin of local firewall $fw; not removing it" >&2; return 1
    fi
    docker image rm "$fw"
  fi
  docker image rm "$app"
}
# Retain old archives as immutable bases for a backend-only repair. Only the
# known previous revision is accepted; unrelated or corrupt files stop release.
PRIOR_PIN=02964b90e4a73fe572ecf681f216239ec932e2b3
PRIOR_DIST="$WORK/previous-${PRIOR_PIN:0:8}"
mkdir -p "$PRIOR_DIST"
for ARCH in amd64 arm64; do
  for TAG in "${TAGS[@]}"; do
    ARCHIVE="$WORK/dist/npm-improved-$TAG-linux-$ARCH.tar.gz"
    OLD="$PRIOR_DIST/$(basename "$ARCHIVE")"
    if [[ -f "$ARCHIVE" ]] && ! verify_archive "$ARCHIVE" "$TAG" "$ARCH" "$PIN" >/dev/null 2>&1; then
      verify_archive "$ARCHIVE" "$TAG" "$ARCH" "$PRIOR_PIN"
      if [[ -e "$OLD" ]]; then
        cmp "$ARCHIVE" "$OLD"
        rm -- "$ARCHIVE"
      else
        mv -- "$ARCHIVE" "$OLD"
      fi
      echo "Preserved previous revision: $OLD"
    fi
  done
done
# Preserve a successfully built image stranded by the earlier docker run failure,
# before another architecture could overwrite its local tag.
for TAG in "${TAGS[@]}"; do
  if docker image inspect "$APP_REPO:$TAG" >/dev/null 2>&1; then
    ARCH=$(docker image inspect --format '{{.Architecture}}' "$APP_REPO:$TAG")
    case "$ARCH" in amd64|arm64) ;; *) echo "Unexpected architecture: $ARCH" >&2; exit 1;; esac
    echo "Recovering existing local $TAG linux/$ARCH"
    package_local "$TAG" "$ARCH"
  fi
done
# Qualify the architecture that failed first, before additional work.
# No public release or registry image is changed before all six archives qualify.
for ARCH in arm64 amd64; do
  for TAG in "${TAGS[@]}"; do
    VERSION="${TAG#v}"
    APP="$APP_REPO:$TAG"
    ARCHIVE="$WORK/dist/npm-improved-$TAG-linux-$ARCH.tar.gz"
    if [[ -e "$ARCHIVE" ]]; then
      echo "=== Reusing retained $TAG linux/$ARCH ==="
      verify_archive "$ARCHIVE" "$TAG" "$ARCH"
    else
      ensure_firewall "$ARCH"
      OLD="$PRIOR_DIST/npm-improved-$TAG-linux-$ARCH.tar.gz"
      if [[ -f "$OLD" ]]; then
        verify_archive "$OLD" "$TAG" "$ARCH" "$PRIOR_PIN"
        (
          set -Eeuo pipefail
          REPAIR_OCI=$(mktemp -d "$WORK/repair.XXXXXXXX")
          trap 'rm -rf -- "$REPAIR_OCI"' EXIT
          python3 - "$TOOLS/scripts/ci/docker-release-to-oci.py" "$PRIOR_DIST" "$REPAIR_OCI" "$TAG" "$ARCH" <<'PY'
import importlib.util, sys
from pathlib import Path
script, assets, output, tag, arch = sys.argv[1:]
spec = importlib.util.spec_from_file_location("oci_converter", script)
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)
mod.convert(Path(assets), Path(output), tag, (arch,))
PY
          echo "=== Overlay collector repair on verified $TAG linux/$ARCH ==="
          docker buildx build --builder "$BUILDER" --progress plain --pull=false \
            --platform "linux/$ARCH" \
            --build-context "npmi_candidate=oci-layout://$REPAIR_OCI:$ARCH" \
            --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$DATE" \
            -f "$SOURCE/docker/Dockerfile.analytics-poll-repair" -t "$APP" --load "$SOURCE"
        )
      else
        echo "=== Build $TAG linux/$ARCH ==="
        docker buildx build --builder "$BUILDER" --progress plain --pull=false \
          --platform "linux/$ARCH" \
          --build-context "npmi_host_base=oci-layout://$WORK/oci:amd64" \
          --build-context "npmi_target_base=oci-layout://$WORK/oci:$ARCH" \
          --build-arg "BUILD_VERSION=$VERSION" --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$DATE" \
          -f "$SOURCE/docker/Dockerfile.analytics-release" -t "$APP" --load "$SOURCE"
      fi
      package_local "$TAG" "$ARCH"
    fi
    # Qualify the exact saved application image, not a rebuilt approximation.
    (
      set -Eeuo pipefail
      CANDIDATE=$(mktemp -d "$WORK/candidate.XXXXXXXX")
      trap 'rm -rf -- "$CANDIDATE"' EXIT
      python3 - "$TOOLS/scripts/ci/docker-release-to-oci.py" "$WORK/dist" "$CANDIDATE" "$TAG" "$ARCH" <<'PY'
import importlib.util, sys
from pathlib import Path
script, assets, output, tag, arch = sys.argv[1:]
spec = importlib.util.spec_from_file_location("oci_converter", script)
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)
mod.convert(Path(assets), Path(output), tag, (arch,))
PY
      npmi_qualify_oci "$BUILDER" "$ARCH" "$CANDIDATE" release "$WORK" "$VERSION"
    )
    echo "PASS: $TAG linux/$ARCH runtime regression suite"
  done
  FWBASE="$FW_REPO:npmi-181-$ARCH-${PIN:0:8}"
  if docker image inspect "$FWBASE" >/dev/null 2>&1; then docker image rm "$FWBASE"; fi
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
