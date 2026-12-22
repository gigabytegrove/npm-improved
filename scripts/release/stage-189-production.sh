#!/usr/bin/env bash
# Build once from verified released artifacts, qualify exact bytes, publish once.
set -Eeuo pipefail
umask 077
export LC_ALL=C GH_PROMPT_DISABLED=1
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -m "${1:?usage: stage-189-production.sh WORK_DIRECTORY}")"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
REPO=gigabytegrove/npm-improved
IMAGE=ghcr.io/$REPO
VERSION=1.8.9
PREFIX=npm-improved-v$VERSION
BASE="$WORK/previous"
DIST="$WORK/dist"
mkdir -p "$WORK" "$BASE/dist" "$DIST" "$WORK/gates"
exec 9>"$WORK/.lock"
flock -n 9
trap 'echo "FAILED at line $LINENO. Retained work: $WORK" >&2' ERR
[[ $(id -u) == 0 && $(hostname -s) == dockeradm ]]
test "$(cat "$SOURCE/.version")" = "$VERSION"
test -z "$(git -C "$SOURCE" status --porcelain --untracked-files=no)"
test "$(gh api "repos/$REPO/branches/release/1.8.9-certificate-expansion" --jq .commit.sha)" = "$PIN"
test "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" = v1.8.8 || test "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" = v1.8.9
for tool in docker python3 curl gh git flock sha256sum; do command -v "$tool" >/dev/null; done

download() {
  local name="$1" hash="$2" destination="$BASE/dist/$1" candidate
  if [[ ! -e "$destination" ]]; then
      curl -fsSL --retry 3 --connect-timeout 20 --max-time 1800 "https://github.com/$REPO/releases/download/v1.8.8/$name" -o "$destination.tmp"
    printf '%s  %s\n' "$hash" "$destination.tmp" | sha256sum -c -
    mv "$destination.tmp" "$destination"
  fi
  printf '%s  %s\n' "$hash" "$destination" | sha256sum -c -
}
download npm-improved-v1.8.8-linux-amd64.tar.gz a2345cd01ed89fda7ebe2f7c6ef47e8cdee54e4af2a52032b928097ac2b88446
download npm-improved-v1.8.8-linux-arm64.tar.gz 919c400696e214723c36dbf50bf73067826cab9fba47df62356c48c58dd078f9
download npm-improved-v1.8.8-host-updater.tar.gz 540d07d21a930019433e773830376015850f757da988f583c5924c9428c0149f
download npm-improved-v1.8.8-SHA256SUMS.txt d0afcba1a4d83a6c0dcef73b0f6b137990ad6f3065c5f4ff241a514e659a3e6b
(cd "$BASE/dist" && sha256sum -c npm-improved-v1.8.8-SHA256SUMS.txt)
if [[ -f "$WORK/source-pin" ]]; then test "$(cat "$WORK/source-pin")" = "$PIN"; else printf '%s\n' "$PIN" > "$WORK/source-pin"; fi
source "$SOURCE/scripts/release/select-builder.sh"
builder="$(select_npmi_builder "$WORK")"
docker buildx inspect --bootstrap "$builder"
convert() {
  local assets="$1" out="$2" tag="$3"
  if [[ ! -f "$out/index.json" ]]; then
    mkdir -p "$out"
    python3 "$SOURCE/scripts/ci/docker-release-to-oci.py" "$assets" "$out" "$tag"
  fi
}
convert "$BASE/dist" "$WORK/base-oci" v1.8.8
BUILD_DATE="$(git -C "$SOURCE" show -s --format=%cI "$PIN")"
if [[ ! -f "$DIST/$PREFIX-SHA256SUMS.txt" ]]; then
  # Avoid rebuilding an archive on resume; use only completed, identity-checked outputs.
  for arch in amd64 arm64; do
    output="$DIST/$PREFIX-linux-$arch.tar.gz"
    if [[ ! -f "$output" ]]; then
      docker buildx build --builder "$builder" --platform "linux/$arch" --network none --provenance=false \
        --build-context "npmi_qualified=oci-layout://$WORK/base-oci:$arch" \
        --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$BUILD_DATE" \
        --tag "$IMAGE:v$VERSION" --output "type=docker,dest=$output.tar" -f "$SOURCE/docker/Dockerfile.release-189" "$SOURCE"
      gzip -1 -c "$output.tar" > "$output.tmp"
      gzip -t "$output.tmp"
      mv "$output.tmp" "$output"
      rm "$output.tar"
    fi
  done
  tar --sort=name --mtime="@$(
      git -C "$SOURCE" show -s --format=%ct "$PIN"
    )" --owner=0 --group=0 --numeric-owner -C "$SOURCE" -czf "$DIST/$PREFIX-host-updater.tar.gz.tmp" \
    .version compose.firewall.yaml scripts/install-host-updater scripts/host-update-dispatch.py scripts/host-update-maintenance.py scripts/update-handoff.sh
  mv "$DIST/$PREFIX-host-updater.tar.gz.tmp" "$DIST/$PREFIX-host-updater.tar.gz"
  (cd "$DIST" && sha256sum "$PREFIX-linux-amd64.tar.gz" "$PREFIX-linux-arm64.tar.gz" "$PREFIX-host-updater.tar.gz" > "$PREFIX-SHA256SUMS.txt.tmp" && mv "$PREFIX-SHA256SUMS.txt.tmp" "$PREFIX-SHA256SUMS.txt")
fi
(cd "$DIST" && sha256sum -c "$PREFIX-SHA256SUMS.txt")
convert "$DIST" "$WORK/release-oci" v1.8.9
receipt="$PIN $(sha256sum "$DIST/$PREFIX-SHA256SUMS.txt" | awk '{print $1}')"
gate() {
  local name="$1"; shift
  local record="$WORK/gates/$name"
  if [[ -f "$record" ]] && [[ "$(cat "$record")" == "$receipt" ]]; then echo "Reusing PASS: $name"; return; fi
  echo "=== $name ==="
  "$@" 2>&1 | tee "$WORK/$name.log"
  printf '%s\n' "$receipt" > "$record.tmp"
  mv "$record.tmp" "$record"
}
source "$SOURCE/scripts/release/qualify-183-image.sh"
gate host-tests python3 -m unittest discover -s "$SOURCE/scripts" -p 'test_host_updater*.py' -v
gate compatibility-tests python3 -m unittest discover -s "$SOURCE/scripts" -p 'test_updater_compatibility.py' -v
for arch in amd64 arm64; do
  gate "runtime-image-$arch" npmi_qualify_oci "$builder" "$arch" "$WORK/release-oci" release "$WORK" "$VERSION"
  # Run the security checks in the actual candidate architecture.
  check_tls() {
    local arch="$1" ctx
    ctx="$(mktemp -d "$WORK/tls.XXXXXXXX")"
    printf 'FROM npmi_candidate\nRUN /usr/local/libexec/npm-improved/assert-post-quantum-tls\n' > "$ctx/Dockerfile"
    docker buildx build --builder "$builder" --platform "linux/$arch" --network none --no-cache \
      --build-context "npmi_candidate=oci-layout://$WORK/release-oci:$arch" --output type=cacheonly "$ctx"
    rm -rf "$ctx"
  }
  gate "tls-$arch" check_tls "$arch"
done
gate runtime bash "$SOURCE/scripts/release/qualify-189-runtime.sh" "$WORK"
gate npmx bash "$SOURCE/scripts/release/qualify-189-npmx.sh" "$WORK"
printf '%s\n%s\n' "$PIN" "$(sha256sum "$DIST/$PREFIX-SHA256SUMS.txt")" > "$WORK/qualification-receipt.txt"
gh auth token --hostname github.com | docker login ghcr.io --username "$(gh api user --jq .login)" --password-stdin
python3 -u "$SOURCE/scripts/release/publish-189-artifacts.py" "$WORK" "$SOURCE" "$PIN"
echo "PASS: published NPMi v$VERSION"
