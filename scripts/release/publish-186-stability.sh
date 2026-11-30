#!/usr/bin/env bash
# Stable v1.8.6: build and qualify locally; publish exact verified artifacts.
set -Eeuo pipefail
umask 077
export LC_ALL=C PYTHONDONTWRITEBYTECODE=1
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
ROOT="${NPMI_BUILD_ROOT:-/root/npm-improved-build}"
REPO=gigabytegrove/npm-improved
IMAGE=ghcr.io/$REPO
TAG=v1.8.6
PREFIX="npm-improved-$TAG"
BASEPIN=7776977285c8cbc405a433422bfcd089e96d3e1b
WORK="$ROOT/tmp/npmi-186.$PIN"
DIST="$WORK/dist"
[[ $(id -u) == 0 && $(hostname -s) == dockeradm && $(uname -m) == x86_64 ]]
[[ $(cat "$SOURCE/.version") == 1.8.6 && -z $(git -C "$SOURCE" status --porcelain) ]]
for CMD in docker gh git python3 sha256sum flock curl gzip tar; do command -v "$CMD" >/dev/null; done
mkdir -p "$ROOT/cache" "$WORK/logs" "$DIST"
exec 9>"$ROOT/cache/.release.lock"
flock -n 9
exec > >(tee -a "$WORK/logs/publish-186.log") 2>&1
trap 'printf "FAILED at line %s: %s\nRetained artifacts: %s\n" "$LINENO" "$BASH_COMMAND" "$WORK" >&2' ERR
echo "Source: $PIN"; echo "Work: $WORK"
gh auth status -h github.com
docker info >/dev/null
LATEST=$(gh api "repos/$REPO/releases/latest" --jq .tag_name)
[[ "$LATEST" == v1.8.5 || "$LATEST" == "$TAG" ]]
if [[ "${NPMI_PUBLISH:-0}" == 1 ]]; then
  USERNAME=$(gh api user --jq .login)
  SCOPES=$(gh api --include user | tr -d '\r' | awk 'tolower($0) ~ /^x-oauth-scopes:/ {sub(/^[^:]*:[[:space:]]*/, ""); print}')
  if ! grep -Eq '(^|,)[[:space:]]*write:packages([[:space:]]*,|$)' <<< "$SCOPES"; then
    echo "ERROR: Run gh auth refresh --hostname github.com --scopes write:packages, then rerun this publisher."
    exit 1
  fi
  gh auth token --hostname github.com | docker login ghcr.io --username "$USERNAME" --password-stdin
fi
cd "$SOURCE"
echo "=== Verifying exact published v1.8.5 foundation ==="
BASE="$ROOT/tmp/npmi-185.$BASEPIN"
if [[ ! -s "$BASE/dist/npm-improved-v1.8.5-linux-amd64.tar.gz" ||
      ! -s "$BASE/dist/npm-improved-v1.8.5-linux-arm64.tar.gz" ||
      ! -s "$BASE/dist/npm-improved-v1.8.5-host-updater.tar.gz" ]]; then
  BASE="$WORK/foundation"
fi
mkdir -p "$BASE/dist"
for SUFFIX in linux-amd64.tar.gz linux-arm64.tar.gz host-updater.tar.gz; do
  FILE="npm-improved-v1.8.5-$SUFFIX"
  if [[ ! -s "$BASE/dist/$FILE" ]]; then
    curl -fSL --retry 3 --connect-timeout 15 --max-time 3600 \
      "https://github.com/$REPO/releases/download/v1.8.5/$FILE" -o "$BASE/dist/$FILE.tmp"
    mv "$BASE/dist/$FILE.tmp" "$BASE/dist/$FILE"
  fi
done
(
  cd "$BASE/dist"
  sha256sum -c <<'SUMS'
703d4c91c5455685f50954a720487edcdb89970549b50ff388552fcc22767ed9  npm-improved-v1.8.5-linux-amd64.tar.gz
8eb0943394ae9182cc005664673ec9d8eab2cdf20d798f645620ae08cea6fd80  npm-improved-v1.8.5-linux-arm64.tar.gz
de9a9141a1a4d930a8f5b758d32cd8e2969e5d9bd1c9b0a3c4d0f8dde0dfbb6a  npm-improved-v1.8.5-host-updater.tar.gz
SUMS
)
# Convert verified release archives once. Never use a mutable local image tag as the foundation.
BASE_OCI="$WORK/base-oci"
if [[ ! -d "$BASE_OCI" ]]; then
  TMP_OCI=$(mktemp -d "$WORK/base-oci.XXXXXXXX")
  rmdir "$TMP_OCI"
  python3 scripts/ci/docker-release-to-oci.py "$BASE/dist" "$TMP_OCI" v1.8.5
  mv "$TMP_OCI" "$BASE_OCI"
fi
verify_oci() {
  python3 - "$1" "$2" "$3" "$4" <<'PY'
import hashlib,json,pathlib,sys,tarfile
dist,root,tag,pin=pathlib.Path(sys.argv[1]),pathlib.Path(sys.argv[2]),sys.argv[3],sys.argv[4]
def blob(d):
    data=(root/"blobs"/"sha256"/d["digest"].removeprefix("sha256:")).read_bytes()
    assert len(data)==d["size"] and "sha256:"+hashlib.sha256(data).hexdigest()==d["digest"]
    return data
seen=set()
for d in json.loads((root/"index.json").read_text())["manifests"]:
    arch=d["platform"]["architecture"]; assert arch in ("amd64","arm64") and arch not in seen
    seen.add(arch)
    assert d["annotations"]["org.opencontainers.image.ref.name"]==arch
    m=json.loads(blob(d)); cfg=blob(m["config"])
    with tarfile.open(dist/f"npm-improved-{tag}-linux-{arch}.tar.gz","r:gz") as tar:
        e=json.load(tar.extractfile("manifest.json"))[0]
        assert tar.extractfile(e["Config"]).read()==cfg
    labels=json.loads(cfg)["config"]["Labels"]
    assert labels["org.opencontainers.image.revision"]==pin
    assert labels["org.opencontainers.image.version"]==tag[1:]
assert seen=={"amd64","arm64"}
PY
}
verify_oci "$BASE/dist" "$BASE_OCI" v1.8.5 "$BASEPIN"
if [[ -f "$DIST/$PREFIX-SHA256SUMS.txt" ]]; then
  (cd "$DIST"; sha256sum -c "$PREFIX-SHA256SUMS.txt")
fi
source scripts/release/select-builder.sh
BUILDER="$(select_npmi_builder "$WORK")"
docker buildx inspect "$BUILDER" --bootstrap
DATE="$(git -C "$SOURCE" show -s --format=%cI "$PIN")"
echo "=== Building stable overlays (AMD64 / ARM64) ==="
for ARCH in amd64 arm64; do
  ARCHIVE="$DIST/$PREFIX-linux-$ARCH.tar.gz"
  if [[ ! -s "$ARCHIVE" ]]; then
    docker buildx build --builder "$BUILDER" --progress plain --platform "linux/$ARCH" \
      --build-context "npmi_qualified=oci-layout://$BASE_OCI:$ARCH" \
      --build-arg "BASE_IMAGE=npmi_qualified" --build-arg BUILD_VERSION=1.8.6 \
      --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$DATE" \
      --provenance=false --tag "$IMAGE:$TAG" \
      --output "type=docker,dest=$WORK/$ARCH.tar" -f docker/Dockerfile.stability-186 . </dev/null
    gzip -1 < "$WORK/$ARCH.tar" > "$ARCHIVE.tmp"
    gzip -t "$ARCHIVE.tmp"
    mv "$ARCHIVE.tmp" "$ARCHIVE"
    rm "$WORK/$ARCH.tar"
  else
    echo "Reusing retained $ARCH candidate"
  fi
  python3 - "$ARCHIVE" "$ARCH" "$PIN" <<'PY'
import hashlib,json,sys,tarfile
archive,arch,pin=sys.argv[1:]
with tarfile.open(archive,"r:gz") as tar:
    items=json.load(tar.extractfile("manifest.json"))
    assert len(items)==1 and items[0]["RepoTags"]==["ghcr.io/gigabytegrove/npm-improved:v1.8.6"]
    data=tar.extractfile(items[0]["Config"]).read()
    cfg=json.loads(data); labels=cfg["config"]["Labels"]
    assert (cfg["os"],cfg["architecture"])==("linux",arch)
    assert labels["org.opencontainers.image.revision"]==pin
    assert labels["org.opencontainers.image.version"]=="1.8.6"
    assert labels["io.gigabytegrove.npmi.deployment"]=="single-container-host"
    assert labels["io.gigabytegrove.npmi.updater-compatibility"]=="dual"
    assert len(cfg["rootfs"]["diff_ids"])==len(items[0]["Layers"])<=100
    print("PASS:",arch,"sha256:"+hashlib.sha256(data).hexdigest())
PY
done
if [[ ! -s "$DIST/$PREFIX-host-updater.tar.gz" ]]; then
  tar --sort=name --mtime="@$(git -C "$SOURCE" show -s --format=%ct "$PIN")" --owner=0 --group=0 --numeric-owner \
    -C "$SOURCE" -cf - scripts/install-host-updater scripts/host-update-dispatch.py scripts/host-update-maintenance.py scripts/update-handoff.sh .version compose.firewall.yaml |
    gzip -n > "$DIST/$PREFIX-host-updater.tar.gz.tmp"
  mv "$DIST/$PREFIX-host-updater.tar.gz.tmp" "$DIST/$PREFIX-host-updater.tar.gz"
fi
(
  cd "$DIST"
  if [[ ! -f "$PREFIX-SHA256SUMS.txt" ]]; then
    sha256sum "$PREFIX-linux-amd64.tar.gz" "$PREFIX-linux-arm64.tar.gz" "$PREFIX-host-updater.tar.gz" > "$PREFIX-SHA256SUMS.txt.tmp"
    mv "$PREFIX-SHA256SUMS.txt.tmp" "$PREFIX-SHA256SUMS.txt"
  fi
  sha256sum -c "$PREFIX-SHA256SUMS.txt"
)
EXPECTED_RECEIPT=$(printf '%s\n' "$PIN" "$(sha256sum "$DIST/$PREFIX-SHA256SUMS.txt")")
RECEIPT="$WORK/qualification-receipt.txt"
gate() {
  local name="$1"; shift
  local receipt="$WORK/gate-$name.txt"
  if [[ -f "$receipt" && $(cat "$receipt") == "$EXPECTED_RECEIPT" ]]; then
    echo "Reusing successful gate: $name"
    return
  fi
  echo "=== Qualification gate: $name ==="
  "$@" </dev/null
  printf '%s\n' "$EXPECTED_RECEIPT" > "$receipt.tmp"
  mv "$receipt.tmp" "$receipt"
}
if [[ -f "$RECEIPT" && $(cat "$RECEIPT") == "$EXPECTED_RECEIPT" ]]; then
  echo "Reusing complete successful qualification of these exact artifacts."
else
  for TEST in scripts/release/qualify-186-{native,embedded,runtime,npmx}.sh; do bash -n "$TEST"; done
  python3 - "$SOURCE/scripts/host-update-maintenance.py" "$DIST" <<'PY'
import importlib.util,pathlib,sys,tempfile
spec=importlib.util.spec_from_file_location("maintenance",sys.argv[1]);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
root=pathlib.Path(sys.argv[2]);prefix="npm-improved-v1.8.6"
with tempfile.TemporaryDirectory() as tmp: m.verify_and_extract("1.8.6",(root/(prefix+"-SHA256SUMS.txt")).read_bytes(),(root/(prefix+"-host-updater.tar.gz")).read_bytes(),pathlib.Path(tmp))
print("PASS: exact maintenance bundle contract")
PY
  gate host-updater python3 -m unittest discover -s scripts -p 'test_host_updater*.py' -v
  gate compatibility python3 -m unittest discover -s scripts -p 'test_updater_compatibility.py' -v
  gate transition python3 -m unittest discover -s scripts -p 'test_transition_to_embedded.py' -v
  OCI="$WORK/candidate-oci"
  if [[ ! -d "$OCI" ]]; then
    TMP_OCI=$(mktemp -d "$WORK/candidate-oci.XXXXXXXX")
    rmdir "$TMP_OCI"
    python3 scripts/ci/docker-release-to-oci.py "$DIST" "$TMP_OCI" "$TAG"
    mv "$TMP_OCI" "$OCI"
  fi
  verify_oci "$DIST" "$OCI" "$TAG" "$PIN"
  source scripts/release/qualify-183-image.sh
  export NPMI_RUNTIME_SOURCE="$SOURCE"
  for ARCH in amd64 arm64; do
    gate "backend-$ARCH" npmi_qualify_oci "$BUILDER" "$ARCH" "$OCI" release "$WORK" 1.8.6
  done
  mkdir -p "$WORK/legacy/v1.8.5"
  for SUFFIX in linux-amd64.tar.gz host-updater.tar.gz; do
    FILE="npm-improved-v1.8.5-$SUFFIX"
    if [[ ! -f "$WORK/legacy/v1.8.5/$FILE" ]]; then
      cp --reflink=auto "$BASE/dist/$FILE" "$WORK/legacy/v1.8.5/$FILE"
    fi
  done
  gate native-185 env NPMI_QUALIFY_OLD_VERSION=1.8.5 bash scripts/release/qualify-186-native.sh "$WORK" "$BASE"
  gate native-184 env NPMI_QUALIFY_OLD_VERSION=1.8.4 bash scripts/release/qualify-186-native.sh "$WORK" "$BASE"
  gate embedded bash scripts/release/qualify-186-embedded.sh "$WORK" "$BASE"
  gate runtime bash scripts/release/qualify-186-runtime.sh "$WORK"
  gate npmx bash scripts/release/qualify-186-npmx.sh "$WORK"
  printf '%s\n' "$EXPECTED_RECEIPT" > "$RECEIPT.tmp"
  mv "$RECEIPT.tmp" "$RECEIPT"
fi
echo "ALL AUTOMATED V1.8.6 QUALIFICATION GATES PASSED"
if [[ "${NPMI_PUBLISH:-0}" != 1 ]]; then
  echo "Qualified artifacts retained: $DIST"
  exit 0
fi
python3 -u scripts/release/publish-186-artifacts.py "$WORK" "$SOURCE" "$PIN"
[[ $(gh api "repos/$REPO/releases/latest" --jq .tag_name) == "$TAG" ]]
echo "NPMi v1.8.6 PUBLISHED"
