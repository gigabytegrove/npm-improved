#!/usr/bin/env bash
# Build once from verified released artifacts, qualify exact bytes, publish once.
set -Eeuo pipefail
umask 077
export LC_ALL=C GH_PROMPT_DISABLED=1
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
WORK="$(realpath -m "${1:?usage: stage-188-production.sh WORK_DIRECTORY}")"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
REPO=gigabytegrove/npm-improved
IMAGE=ghcr.io/$REPO
VERSION=1.8.8
PREFIX=npm-improved-v$VERSION
BASE="$WORK/previous"
DIST="$WORK/dist"
mkdir -p "$WORK" "$BASE/dist" "$DIST" "$WORK/gates"
exec 9>"$WORK/.lock"
flock -n 9
trap 'echo "FAILED at line $LINENO. Retained work: $WORK" >&2' ERR
test "$(cat "$SOURCE/.version")" = "$VERSION"
test -z "$(git -C "$SOURCE" status --porcelain --untracked-files=no)"
test "$(gh api "repos/$REPO/branches/release/1.8.8-production" --jq .commit.sha)" = "$PIN"
test "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" = v1.8.7 || test "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" = v1.8.8
for tool in docker python3 curl gh git flock sha256sum; do command -v "$tool" >/dev/null; done

download() {
  local name="$1" hash="$2" destination="$BASE/dist/$1" candidate
  if [[ ! -e "$destination" ]]; then
    candidate="/root/gigabytegrove-pqc/20261206T081411Z/production-release/npm-improved/dist/$name"
    if [[ -f "$candidate" ]] && printf '%s  %s\n' "$hash" "$candidate" | sha256sum -c - >/dev/null; then
      cp --reflink=auto "$candidate" "$destination.tmp"
    else
      curl -fsSL --retry 3 --connect-timeout 20 --max-time 1800 "https://github.com/$REPO/releases/download/v1.8.7/$name" -o "$destination.tmp"
    fi
    printf '%s  %s\n' "$hash" "$destination.tmp" | sha256sum -c -
    mv "$destination.tmp" "$destination"
  fi
  printf '%s  %s\n' "$hash" "$destination" | sha256sum -c -
}
download npm-improved-v1.8.7-linux-amd64.tar.gz 945bea376deb3040dd3810ce8018d81d9ba64e6234cc0df63c0e685e6c54a7bf
download npm-improved-v1.8.7-linux-arm64.tar.gz 15d5d8e91247eb5c966d918472a7636556cd14933fe437bfcfb94202093d59c6
download npm-improved-v1.8.7-host-updater.tar.gz 30b58d03abdf0b56735a4553c918b70ed6deebe1d384a2803fa0fdabd6433766
download npm-improved-v1.8.7-SHA256SUMS.txt 4413905dc3b8e01e77e292894800e7a54adce3a1d7b69cfcbb26b1529635a333
(cd "$BASE/dist" && sha256sum -c npm-improved-v1.8.7-SHA256SUMS.txt)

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
convert "$BASE/dist" "$WORK/base-oci" v1.8.7
# Optional reuse of the exact previously qualified 1.8.8 filesystem.
# The old manifest and config hashes are pinned to the retained build log.
FOUNDATION="$WORK/base-oci"
OVERLAY="$SOURCE/docker/Dockerfile.release-188"
if [[ -n "${NPMI_188_SEED_DIST:-}" ]]; then
  SEED="$(realpath -e "$NPMI_188_SEED_DIST")"
  (cd "$SEED" && sha256sum -c "$PREFIX-SHA256SUMS.txt")
  python3 - "$SEED" <<'PY'
import hashlib,json,pathlib,sys,tarfile
seed=pathlib.Path(sys.argv[1])
expected={
 "amd64":"f6f3964f9c4821205caaedaa6bb8a7705ea31cd67488257fb95d2b610ed259cd",
 "arm64":"a054ba7a7299d3b78ac0002a3f6d17286f154d82fc68c3c730d9550e04c7b441",
}
for arch,digest in expected.items():
    with tarfile.open(seed/f"npm-improved-v1.8.8-linux-{arch}.tar.gz","r:gz") as t:
        rows=json.load(t.extractfile("manifest.json"))
        assert len(rows)==1 and rows[0]["RepoTags"]==["ghcr.io/gigabytegrove/npm-improved:v1.8.8"]
        raw=t.extractfile(rows[0]["Config"]).read()
        assert hashlib.sha256(raw).hexdigest()==digest
        config=json.loads(raw)
        assert config["architecture"]==arch
        assert config["config"]["Labels"]["org.opencontainers.image.revision"]=="aca1dc9f42cf70bca7f565dca4d10b4b781e0ece"
        print("PASS: retained exact 1.8.8 runtime",arch)
PY
  convert "$SEED" "$WORK/seed-oci" v1.8.8
  FOUNDATION="$WORK/seed-oci"
  OVERLAY="$SOURCE/docker/Dockerfile.release-188-promote"
fi
BUILD_DATE="$(git -C "$SOURCE" show -s --format=%cI "$PIN")"
if [[ ! -f "$DIST/$PREFIX-SHA256SUMS.txt" ]]; then
  # Avoid rebuilding an archive on resume; use only completed, identity-checked outputs.
  for arch in amd64 arm64; do
    output="$DIST/$PREFIX-linux-$arch.tar.gz"
    if [[ ! -f "$output" ]]; then
      ctx="$(mktemp -d "$WORK/overlay.XXXXXXXX")"
      cp "$OVERLAY" "$ctx/Dockerfile"
      docker buildx build --builder "$builder" --platform "linux/$arch" --network none --provenance=false \
        --build-context "npmi_qualified=oci-layout://$FOUNDATION:$arch" \
        --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$BUILD_DATE" \
        --tag "$IMAGE:v$VERSION" --output "type=docker,dest=$output.tar" "$ctx"
      gzip -1 -c "$output.tar" > "$output.tmp"
      gzip -t "$output.tmp"
      mv "$output.tmp" "$output"
      rm "$output.tar"
      rm -rf "$ctx"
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
# Prove the only new runtime layer is the explicit version identity change.
python3 - "$WORK" "$PIN" "${NPMI_188_SEED_DIST:-}" <<'PY'
import json,sys,tarfile,pathlib,copy
w=pathlib.Path(sys.argv[1]); pin=sys.argv[2]
seed=pathlib.Path(sys.argv[3]) if sys.argv[3] else None
def config(path,tag):
    with tarfile.open(path,"r:gz") as t:
        records=json.load(t.extractfile("manifest.json"))
        assert len(records)==1 and records[0]["RepoTags"]==["ghcr.io/gigabytegrove/npm-improved:"+tag]
        return json.load(t.extractfile(records[0]["Config"]))
for arch in ("amd64","arm64"):
    old=config(w/"previous/dist"/f"npm-improved-v1.8.7-linux-{arch}.tar.gz","v1.8.7")
    new=config(w/"dist"/f"npm-improved-v1.8.8-linux-{arch}.tar.gz","v1.8.8")
    assert old["architecture"]==new["architecture"]==arch
    assert old["rootfs"]["diff_ids"]==new["rootfs"]["diff_ids"][:-1]
    if seed is not None:
        retained=config(seed/f"npm-improved-v1.8.8-linux-{arch}.tar.gz","v1.8.8")
        assert retained["rootfs"]==new["rootfs"]
        def execution_identity(config):
            result=copy.deepcopy(config["config"])
            result["Env"]=[v for v in result.get("Env",[]) if v.split("=",1)[0] not in {"NPM_BUILD_COMMIT","NPM_BUILD_DATE"}]
            for key in ("org.opencontainers.image.revision","org.opencontainers.image.created"):
                result["Labels"].pop(key,None)
            return result
        assert execution_identity(retained)==execution_identity(new)
        print("PASS: identical retained runtime filesystem and execution settings",arch)
    assert new["config"]["Labels"]["org.opencontainers.image.revision"]==pin
    assert new["config"]["Labels"]["org.opencontainers.image.version"]=="1.8.8"
    assert new["config"]["Labels"]["io.gigabytegrove.npmi.updater-compatibility"]=="dual"
    assert "NPM_BUILD_VERSION=1.8.8" in new["config"]["Env"]
    print("PASS: inherited verified runtime and release identity",arch)
PY
convert "$DIST" "$WORK/release-oci" v1.8.8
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
gate legacy-180 bash "$SOURCE/scripts/release/qualify-180-recovery-188.sh" "$WORK" "$BASE"
for old in 1.8.2 1.8.4 1.8.5 1.8.6 1.8.7; do
  gate "native-$old" env NPMI_QUALIFY_OLD_VERSION="$old" bash "$SOURCE/scripts/release/qualify-188-native.sh" "$WORK" "$BASE"
done
gate embedded bash "$SOURCE/scripts/release/qualify-188-embedded.sh" "$WORK" "$BASE"
gate runtime bash "$SOURCE/scripts/release/qualify-188-runtime.sh" "$WORK"
gate npmx bash "$SOURCE/scripts/release/qualify-188-npmx.sh" "$WORK"
printf '%s\n%s\n' "$PIN" "$(sha256sum "$DIST/$PREFIX-SHA256SUMS.txt")" > "$WORK/qualification-receipt.txt"
echo "PASS: all exact artifact gates"
# The caller's authenticated account is needed for GHCR and release publication.
gh auth token --hostname github.com | docker login ghcr.io --username "$(gh api user --jq .login)" --password-stdin
python3 -u "$SOURCE/scripts/release/publish-188-artifacts.py" "$WORK" "$SOURCE" "$PIN"
echo "PASS: published NPMi v$VERSION"
