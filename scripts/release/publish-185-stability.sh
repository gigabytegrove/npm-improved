#!/usr/bin/env bash
# Build one stability candidate and its opt-in compatibility tag on dockeradm.
# No GitHub Actions, no production Docker container or firewall modifications.
set -Eeuo pipefail
umask 077
export PYTHONDONTWRITEBYTECODE=1
SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
PIN="$(git -C "$SOURCE" rev-parse HEAD)"
REPO=gigabytegrove/npm-improved
IMAGE=ghcr.io/$REPO
TAG=v1.8.5
PREFIX="npm-improved-$TAG"
ROOT="${NPMI_BUILD_ROOT:-/root/npm-improved-build}"
BASE="$(realpath -e "${1:?Specify the retained qualified 1.8.3 build directory}")"
[[ $(id -u) == 0 && $(hostname -s) == dockeradm && $(uname -m) == x86_64 ]]
[[ $(cat "$SOURCE/.version") == 1.8.5 && -z $(git -C "$SOURCE" status --porcelain) ]]
[[ -d "$BASE/candidate-oci" && -d "$BASE/dist" ]]
for CMD in docker gh git python3 sha256sum flock curl gzip; do command -v "$CMD" >/dev/null; done
gh auth status -h github.com
docker info >/dev/null
mkdir -p "$ROOT/cache" "$ROOT/tmp"
exec 9>"$ROOT/cache/.release.lock"
flock -n 9
WORK="$ROOT/tmp/npmi-185.$PIN"
DIST="$WORK/dist"
mkdir -p "$DIST" "$WORK/logs"
exec > >(tee -a "$WORK/logs/publish-185.log") 2>&1
trap 'printf "FAILED at line %s: %s\nRetained artifacts: %s\n" "$LINENO" "$BASH_COMMAND" "$WORK" >&2' ERR
echo "Source: $PIN"; echo "Work: $WORK"
LATEST=$(gh api "repos/$REPO/releases/latest" --jq .tag_name)
[[ "$LATEST" == v1.8.4 || "$LATEST" == "$TAG" ]]
echo "=== Verifying exact published v1.8.3 foundation ==="
python3 - "$BASE" <<'PY'
import hashlib,json,pathlib,sys,tarfile
base=pathlib.Path(sys.argv[1])
expected={
 "amd64": ("425b2b167c47e7605d6874b2234b84934a9628b8040ecefcafd8f802eb03de30", "55e4f114810b724124aaee711a465e9c0b9a86c203386af4ad56725558beb0da"),
 "arm64": ("9f28ac05f5541db1996accfc4ded27f0a2a04074fef3fa6b0c3146ea30471a6d", "588f0419bc304bde1e6af12804d4c0742a0a52713c082e22f2ce93cf3cdc4722"),
}
root=base/"candidate-oci"
index=json.loads((root/"index.json").read_text())
def blob(d):
    data=(root/"blobs"/"sha256"/d["digest"].removeprefix("sha256:")).read_bytes()
    assert len(data)==d["size"] and "sha256:"+hashlib.sha256(data).hexdigest()==d["digest"]
    return data
seen=set()
for d in index["manifests"]:
    arch=d["platform"]["architecture"]
    assert arch in expected and arch not in seen
    seen.add(arch)
    digest,config=expected[arch]
    archive=base/"dist"/f"npm-improved-v1.8.3-linux-{arch}.tar.gz"
    with archive.open("rb") as f: assert hashlib.file_digest(f,"sha256").hexdigest()==digest
    manifest=json.loads(blob(d))
    assert manifest["config"]["digest"]=="sha256:"+config
    cfg=json.loads(blob(manifest["config"]))
    assert cfg["architecture"]==arch and cfg["os"]=="linux"
    assert cfg["config"]["Labels"]["org.opencontainers.image.revision"]=="524c2f562af9b0b2e9e89e3fabd012368b8d09a9"
    assert len(cfg["rootfs"]["diff_ids"])==len(manifest["layers"])==22
    assert d["annotations"]["org.opencontainers.image.ref.name"]==arch
    print("PASS: original qualified foundation",arch)
assert seen==set(expected)
PY
cd "$SOURCE"
for TEST in scripts/release/qualify-185-{native,embedded,runtime,npmx}.sh; do bash -n "$TEST"; done
python3 -c 'import ast,pathlib; [ast.parse(pathlib.Path(p).read_text()) for p in ("scripts/release/qualification-release-proxy.py","scripts/release/qualification-traffic.py")]'
sh -n scripts/update-handoff.sh
bash -n scripts/install-host-updater
python3 -m unittest discover -s scripts -p "test_host_updater*.py" -v
python3 -m unittest discover -s scripts -p "test_updater_compatibility.py" -v
python3 -m unittest discover -s scripts -p "test_transition_to_embedded.py" -v
source scripts/release/select-builder.sh
BUILDER="$(select_npmi_builder "$WORK")"
docker buildx inspect "$BUILDER" --bootstrap
DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "=== Building the bounded stability overlay, both supported architectures ==="
for TAG in v1.8.5 v1.8.5-rc.1; do
  LABEL=single-container-host
  [[ "$TAG" != v1.8.5-rc.1 ]] || LABEL=self-contained-host
  for ARCH in amd64 arm64; do
    ARCHIVE="$DIST/npm-improved-$TAG-linux-$ARCH.tar.gz"
    if [[ ! -s "$ARCHIVE" ]]; then
      docker buildx build --builder "$BUILDER" --progress plain --platform "linux/$ARCH" \
        --build-context "npmi_qualified=oci-layout://$BASE/candidate-oci:$ARCH" \
        --build-arg "BUILD_COMMIT=$PIN" --build-arg "BUILD_DATE=$DATE" \
        --build-arg "RELEASE_VERSION=${TAG#v}" --build-arg "DEPLOYMENT_LABEL=$LABEL" \
        --provenance=false --tag "$IMAGE:$TAG" \
        --output "type=docker,dest=$WORK/$ARCH.tar" -f docker/Dockerfile.stability-185 .
      gzip -1 < "$WORK/$ARCH.tar" > "$ARCHIVE.tmp"
      gzip -t "$ARCHIVE.tmp"
      mv "$ARCHIVE.tmp" "$ARCHIVE"
      rm "$WORK/$ARCH.tar"
    else
      echo "Reusing retained candidate $TAG $ARCH"
    fi
    python3 - "$ARCHIVE" "$IMAGE:$TAG" "$ARCH" "$PIN" "${TAG#v}" "$LABEL" <<'PY'
import hashlib,json,sys,tarfile
archive,tag,arch,pin,version,label=sys.argv[1:]
with tarfile.open(archive,"r:gz") as tar:
    items=json.load(tar.extractfile("manifest.json"))
    assert len(items)==1 and items[0]["RepoTags"]==[tag]
    data=tar.extractfile(items[0]["Config"]).read()
    cfg=json.loads(data);labels=cfg["config"]["Labels"]
    assert (cfg["os"],cfg["architecture"])==("linux",arch)
    assert labels["org.opencontainers.image.revision"]==pin
    assert labels["org.opencontainers.image.version"]==version
    assert labels["io.gigabytegrove.npmi.deployment"]==label
    assert labels["io.gigabytegrove.npmi.updater-compatibility"]=="dual"
    assert 22 <= len(cfg["rootfs"]["diff_ids"]) == len(items[0]["Layers"]) <= 35
    print("PASS: candidate",tag,arch,len(items[0]["Layers"]),"layers","sha256:"+hashlib.sha256(data).hexdigest())
PY
  done
done
TAG=v1.8.5
PREFIX="npm-improved-$TAG"
echo "=== Verifying exact legacy updater bundle contract ==="
tar --sort=name --mtime="@$(git -C "$SOURCE" show -s --format=%ct "$PIN")" --owner=0 --group=0 --numeric-owner \
  -C "$SOURCE" -cf - scripts/install-host-updater scripts/host-update-dispatch.py scripts/host-update-maintenance.py scripts/update-handoff.sh .version compose.firewall.yaml |
  gzip -n > "$DIST/$PREFIX-host-updater.tar.gz.tmp"
mv "$DIST/$PREFIX-host-updater.tar.gz.tmp" "$DIST/$PREFIX-host-updater.tar.gz"
(cd "$DIST"; sha256sum "$PREFIX-linux-amd64.tar.gz" "$PREFIX-linux-arm64.tar.gz" "$PREFIX-host-updater.tar.gz" > "$PREFIX-SHA256SUMS.txt"; sha256sum -c "$PREFIX-SHA256SUMS.txt")
(cd "$DIST"; sha256sum npm-improved-v1.8.5-rc.1-linux-amd64.tar.gz npm-improved-v1.8.5-rc.1-linux-arm64.tar.gz > npm-improved-v1.8.5-rc.1-SHA256SUMS.txt; sha256sum -c npm-improved-v1.8.5-rc.1-SHA256SUMS.txt)
python3 - "$SOURCE/scripts/host-update-maintenance.py" "$DIST" <<'PY'
import importlib.util,pathlib,sys,tempfile
spec=importlib.util.spec_from_file_location("maintenance",sys.argv[1]);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
root=pathlib.Path(sys.argv[2]);prefix="npm-improved-v1.8.5"
with tempfile.TemporaryDirectory() as tmp: m.verify_and_extract("1.8.5",(root/(prefix+"-SHA256SUMS.txt")).read_bytes(),(root/(prefix+"-host-updater.tar.gz")).read_bytes(),pathlib.Path(tmp))
print("PASS: exact legacy maintenance bundle contract")
PY
RECEIPT="$WORK/qualification-receipt.txt"
EXPECTED_RECEIPT=$(printf '%s\n' "$PIN" "$(sha256sum "$DIST/npm-improved-v1.8.5-SHA256SUMS.txt" "$DIST/npm-improved-v1.8.5-rc.1-SHA256SUMS.txt")")
if [[ -f "$RECEIPT" && $(cat "$RECEIPT") == "$EXPECTED_RECEIPT" ]]; then
  echo "Reusing successful qualification of these exact source and artifact checksums."
else
rm -f "$RECEIPT"
echo "=== Both architecture execution and full backend tests ==="
source "$SOURCE/scripts/release/qualify-183-image.sh"
export NPMI_RUNTIME_SOURCE="$SOURCE"
for TAG in v1.8.5 v1.8.5-rc.1; do
  OCI="$WORK/oci-$TAG"
  if [[ ! -d "$OCI" ]]; then
    python3 "$SOURCE/scripts/ci/docker-release-to-oci.py" "$DIST" "$OCI" "$TAG"
  fi
  python3 - "$DIST" "$OCI" "$TAG" <<'PY'
import hashlib,json,pathlib,sys,tarfile
dist,root,tag=pathlib.Path(sys.argv[1]),pathlib.Path(sys.argv[2]),sys.argv[3]
def blob(d):
    data=(root/"blobs"/"sha256"/d["digest"].removeprefix("sha256:")).read_bytes()
    assert len(data)==d["size"] and "sha256:"+hashlib.sha256(data).hexdigest()==d["digest"]
    return data
seen=set()
for d in json.loads((root/"index.json").read_text())["manifests"]:
    arch=d["platform"]["architecture"]; assert arch in ("amd64","arm64") and arch not in seen
    seen.add(arch)
    m=json.loads(blob(d))
    with tarfile.open(dist/f"npm-improved-{tag}-linux-{arch}.tar.gz","r:gz") as tar:
        e=json.load(tar.extractfile("manifest.json"))[0]
        assert tar.extractfile(e["Config"]).read()==blob(m["config"])
assert seen=={"amd64","arm64"}
PY
  for ARCH in amd64 arm64; do
    npmi_qualify_oci "$BUILDER" "$ARCH" "$OCI" release "$WORK" "${TAG#v}"
  done
done
echo "=== Actual native, embedded, firewall, database and two-node runtime gates ==="
NPMI_QUALIFY_OLD_VERSION=1.8.2 bash "$SOURCE/scripts/release/qualify-185-native.sh" "$WORK" "$BASE" </dev/null
NPMI_QUALIFY_OLD_VERSION=1.8.4 bash "$SOURCE/scripts/release/qualify-185-native.sh" "$WORK" "$BASE" </dev/null
bash "$SOURCE/scripts/release/qualify-185-embedded.sh" "$WORK" "$BASE" </dev/null
bash "$SOURCE/scripts/release/qualify-185-runtime.sh" "$WORK" </dev/null
bash "$SOURCE/scripts/release/qualify-185-npmx.sh" "$WORK" </dev/null
echo "ALL AUTOMATED V1.8.5 QUALIFICATION GATES PASSED"
printf '%s\n' "$EXPECTED_RECEIPT" > "$RECEIPT.tmp"
mv "$RECEIPT.tmp" "$RECEIPT"
fi
# Keep both tags unpublished if the operator requested build/qualification only.
if [[ "${NPMI_PUBLISH:-0}" != 1 ]]; then
  echo "Qualified artifacts retained in $DIST; no registry or release publication requested."
  exit 0
fi
for TAG in v1.8.5-rc.1 v1.8.5; do
PREFIX="npm-improved-$TAG"
echo "=== Publishing qualified images: $TAG ==="
for ARCH in amd64 arm64; do
  docker load -i "$DIST/$PREFIX-linux-$ARCH.tar.gz"
  [[ $(docker image inspect -f '{{.Architecture}}' "$IMAGE:$TAG") == "$ARCH" ]]
  docker tag "$IMAGE:$TAG" "$IMAGE:$TAG-$ARCH"
  docker push --platform "linux/$ARCH" "$IMAGE:$TAG-$ARCH"
done
docker buildx imagetools create --tag "$IMAGE:$TAG" --tag "$IMAGE:${TAG#v}" "$IMAGE:$TAG-amd64" "$IMAGE:$TAG-arm64"
python3 - "$DIST" "$REPO" "$TAG" <<'PY'
import hashlib,json,pathlib,sys,tarfile,urllib.parse,urllib.request
root=pathlib.Path(sys.argv[1]);repo,tag=sys.argv[2:]
expected={}
for arch in ("amd64","arm64"):
    with tarfile.open(root/f"npm-improved-{tag}-linux-{arch}.tar.gz","r:gz") as tar:
        e=json.load(tar.extractfile("manifest.json"))[0]
        expected[arch]="sha256:"+hashlib.sha256(tar.extractfile(e["Config"]).read()).hexdigest()
query=urllib.parse.urlencode({"service":"ghcr.io","scope":f"repository:{repo}:pull"})
with urllib.request.urlopen("https://ghcr.io/token?"+query,timeout=30) as r: token=json.load(r)["token"]
accept="application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"
def manifest(ref):
    req=urllib.request.Request(f"https://ghcr.io/v2/{repo}/manifests/{ref}",headers={"Authorization":"Bearer "+token,"Accept":accept})
    with urllib.request.urlopen(req,timeout=60) as r:return json.load(r)
seen=set()
for item in manifest(tag)["manifests"]:
    arch=item["platform"]["architecture"];assert item["platform"]["os"]=="linux" and arch in expected and arch not in seen
    assert manifest(item["digest"])["config"]["digest"]==expected[arch]
    seen.add(arch)
assert seen==set(expected)
print("PASS: exact image configurations and anonymous public registry access")
PY
PRERELEASE=false
SUFFIXES=(linux-amd64.tar.gz linux-arm64.tar.gz SHA256SUMS.txt)
NOTES="$SOURCE/.github/release-notes/v1.8.5.md"
if [[ "$TAG" == v1.8.5-rc.1 ]]; then
  PRERELEASE=true
  NOTES="$SOURCE/.github/release-notes/v1.8.5-rc.1.md"
else
  SUFFIXES+=(host-updater.tar.gz)
fi
if ! gh release view "$TAG" -R "$REPO" >/dev/null 2>&1; then
  ARGS=(--target "$PIN" --draft --title "NPM Improved $TAG" --notes-file "$NOTES")
  [[ "$PRERELEASE" != true ]] || ARGS+=(--prerelease)
  gh release create "$TAG" -R "$REPO" "${ARGS[@]}"
fi
RID=$(gh api "repos/$REPO/releases?per_page=100" --jq ".[] | select(.tag_name==\"$TAG\") | .id")
[[ "$RID" =~ ^[0-9]+$ ]]
[[ $(gh api "repos/$REPO/releases/$RID" --jq .target_commitish) == "$PIN" ]]
[[ $(gh api "repos/$REPO/releases/$RID" --jq .prerelease) == "$PRERELEASE" ]]
for SUFFIX in "${SUFFIXES[@]}"; do
  FILE="$PREFIX-$SUFFIX"
  ASSETS=$(gh api "repos/$REPO/releases/$RID" --jq '.assets[].name')
  if ! grep -Fxq "$FILE" <<< "$ASSETS"; then
    [[ $(gh api "repos/$REPO/releases/$RID" --jq .draft) == true ]]
    gh release upload "$TAG" "$DIST/$FILE" -R "$REPO"
  fi
done
gh api "repos/$REPO/releases/$RID" > "$WORK/release-metadata-$TAG.json"
python3 - "$DIST" "$WORK/release-metadata-$TAG.json" "$PREFIX" "${SUFFIXES[@]}" <<'PY'
import hashlib,json,pathlib,sys
root=pathlib.Path(sys.argv[1]);assets=json.loads(pathlib.Path(sys.argv[2]).read_text())["assets"];prefix=sys.argv[3]
expected={prefix+"-"+s for s in sys.argv[4:]}
assert len(assets)==len(expected) and {a["name"] for a in assets}==expected
for a in assets:
    p=root/a["name"]
    with p.open("rb") as f:digest=hashlib.file_digest(f,"sha256").hexdigest()
    assert a["state"]=="uploaded" and a["size"]==p.stat().st_size and a["digest"]=="sha256:"+digest
    print("PASS: uploaded",a["name"])
PY
printf '%s\n' "$RID" > "$WORK/release-id-$TAG"
done
# Both complete drafts and exact public registry images are verified before
# either release becomes visible. Stable users see only one new stable tag.
for TAG in v1.8.5-rc.1 v1.8.5; do
  RID=$(cat "$WORK/release-id-$TAG")
  if [[ $(gh api "repos/$REPO/releases/$RID" --jq .draft) == true ]]; then
    if [[ "$TAG" == v1.8.5-rc.1 ]]; then
      gh api --method PATCH "repos/$REPO/releases/$RID" -F draft=false -F prerelease=true -f make_latest=false --jq .html_url
    else
      gh api --method PATCH "repos/$REPO/releases/$RID" -F draft=false -F prerelease=false -f make_latest=true --jq .html_url
    fi
  fi
done
[[ $(gh api "repos/$REPO/releases/latest" --jq .tag_name) == v1.8.5 ]]
echo "NPMi v1.8.5 PUBLISHED — normal production users: Settings > Update > Stable."
echo "Previously stranded v1.8.3 embedded users: Alpha compatibility v1.8.5-rc.1, then Stable v1.8.5."
echo "No production containers modified by this publisher. Registry latest alias unchanged."
