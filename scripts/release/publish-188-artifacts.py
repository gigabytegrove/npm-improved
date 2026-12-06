#!/usr/bin/env python3
"""Publish only the exact qualified stable archives; safe to resume after failure."""
import hashlib
import json
import pathlib
import re
import subprocess
import sys
import tarfile
import urllib.error
import urllib.parse
import urllib.request

work, source = map(pathlib.Path, sys.argv[1:3])
pin = sys.argv[3]
dist = work / "dist"
repo = "gigabytegrove/npm-improved"
image = "ghcr.io/" + repo
tag = "v1.8.8"
base = f"repos/{repo}/releases"
prefix = f"npm-improved-{tag}"
sums = dist / f"{prefix}-SHA256SUMS.txt"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def run(*args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def capture(*args, **kwargs):
    return run(*args, text=True, stdout=subprocess.PIPE, **kwargs).stdout


def sha(path):
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def api(path, method="GET", body=None):
    args = ["gh", "api", "--method", method, path]
    if body is not None:
        args += ["--input", "-"]
    return json.loads(capture(*args, input=json.dumps(body) if body is not None else None))


require(re.fullmatch(r"[0-9a-f]{40}", pin), "Invalid source revision")
require(capture("git", "-C", str(source), "rev-parse", "HEAD").strip() == pin, "Source mismatch")
expected_receipt = f"{pin}\n{sha(sums)}  {sums}\n"
require((work / "qualification-receipt.txt").read_text() == expected_receipt, "Qualification receipt mismatch")
run("sha256sum", "-c", sums.name, cwd=dist)
require(api(base + "/latest")["tag_name"] in ("v1.8.7", tag), "Unexpected latest release")

expected = {}
expected_ids = {}
for arch in ("amd64", "arm64"):
    archive = dist / f"{prefix}-linux-{arch}.tar.gz"
    with tarfile.open(archive, "r:gz") as tar:
        manifest = json.load(tar.extractfile("manifest.json"))
        require(len(manifest) == 1 and manifest[0]["RepoTags"] == [f"{image}:{tag}"], "Wrong archive tag")
        raw = tar.extractfile(manifest[0]["Config"]).read()
        config = json.loads(raw)
        labels = config["config"]["Labels"]
        require(config["architecture"] == arch and labels["org.opencontainers.image.revision"] == pin
                and labels["org.opencontainers.image.version"] == tag[1:], "Wrong image identity")
        expected[arch] = "sha256:" + hashlib.sha256(raw).hexdigest()
        expected_ids[arch] = {expected[arch]}
        # Docker with the containerd image store may report the manifest
        # digest instead of the configuration digest as its image ID.
        try:
            index = json.load(tar.extractfile("index.json"))
        except KeyError:
            index = {"manifests": []}
        for descriptor in index.get("manifests", []):
            digest = descriptor["digest"]
            if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
                continue
            manifest_raw = tar.extractfile("blobs/sha256/" + digest[7:]).read()
            require("sha256:" + hashlib.sha256(manifest_raw).hexdigest() == digest, "Manifest digest mismatch")
            description = json.loads(manifest_raw)
            if description.get("config", {}).get("digest") == expected[arch]:
                expected_ids[arch].add(digest)

query = urllib.parse.urlencode({"service": "ghcr.io", "scope": f"repository:{repo}:pull"})
accept = ", ".join(["application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json",
                    "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"])


def manifest(ref, allow_missing=False):
    with urllib.request.urlopen("https://ghcr.io/token?" + query, timeout=30) as response:
        token = json.load(response)["token"]
    request = urllib.request.Request(f"https://ghcr.io/v2/{repo}/manifests/{ref}",
                                    headers={"Authorization": "Bearer " + token, "Accept": accept})
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        if allow_missing and error.code == 404:
            return None
        raise


def check_index(ref):
    index = manifest(ref, True)
    if index is None:
        return False
    got = {}
    for item in index["manifests"]:
        platform = item["platform"]
        arch = platform["architecture"]
        require(platform["os"] == "linux" and arch in expected and arch not in got, "Wrong registry platform")
        got[arch] = manifest(item["digest"])["config"]["digest"]
    require(got == expected, f"Existing index {ref} differs from qualified images; refusing overwrite")
    print("PASS: anonymous registry verification", ref)
    return True


# Check existing tags before pushing any missing architecture.
main = check_index(tag)
alias = check_index(tag[1:])
if not (main and alias):
    for arch in expected:
        ref = f"{tag}-{arch}"
        existing = manifest(ref, True)
        if existing is not None:
            require(existing["config"]["digest"] == expected[arch], f"Existing architecture {ref} differs")
            print("Reusing published", ref)
            continue
        run("docker", "load", "-i", str(dist / f"{prefix}-linux-{arch}.tar.gz"))
        require(capture("docker", "image", "inspect", "-f", "{{.Id}}", f"{image}:{tag}").strip() in expected_ids[arch],
                "Loaded image differs")
        require(capture("docker", "image", "inspect", "-f", "{{.Architecture}}", f"{image}:{tag}").strip() == arch, "Loaded architecture differs")
        run("docker", "tag", f"{image}:{tag}", f"{image}:{ref}")
        run("docker", "push", "--platform", f"linux/{arch}", f"{image}:{ref}")
        require(manifest(ref)["config"]["digest"] == expected[arch], "Published architecture differs")
    args = ["docker", "buildx", "imagetools", "create"]
    if not main:
        args += ["--tag", f"{image}:{tag}"]
    if not alias:
        args += ["--tag", f"{image}:{tag[1:]}"]
    run(*args, f"{image}:{tag}-amd64", f"{image}:{tag}-arm64")
require(check_index(tag) and check_index(tag[1:]), "Registry verification incomplete")


def validate(release):
    require(release["tag_name"] == tag and release["target_commitish"] == pin and not release["prerelease"],
            "Release identity differs")
    require(isinstance(release["id"], int), "Release ID invalid")
    return release


# Capture the numeric ID directly from creation; persist it before uploading.
rid_file = work / "release-id-v1.8.8"
if rid_file.exists():
    release = validate(api(f"{base}/{int(rid_file.read_text())}"))
else:
    matches = []
    page = 1
    while True:
        rows = api(f"{base}?per_page=100&page={page}")
        matches.extend(row for row in rows if row["tag_name"] == tag)
        if len(rows) < 100:
            break
        page += 1
    require(len(matches) <= 1, "Duplicate release drafts")
    if matches:
        release = validate(matches[0])
    else:
        notes = (source / ".github/release-notes/v1.8.8.md").read_text()
        release = validate(api(base, "POST", {"tag_name": tag, "target_commitish": pin,
                                             "name": "NPM Improved v1.8.8", "body": notes,
                                             "draft": True, "prerelease": False}))
    temporary = rid_file.with_suffix(".tmp")
    temporary.write_text(str(release["id"]) + "\n")
    temporary.replace(rid_file)
rid = release["id"]
print("Release ID:", rid)
wanted = {}
for suffix in ("linux-amd64.tar.gz", "linux-arm64.tar.gz", "host-updater.tar.gz", "SHA256SUMS.txt"):
    file = dist / f"{prefix}-{suffix}"
    wanted[file.name] = (file.stat().st_size, "sha256:" + sha(file))


def inspect():
    current = validate(api(f"{base}/{rid}"))
    result = {}
    for asset in current["assets"]:
        name = asset["name"]
        require(name in wanted and name not in result, "Unexpected release asset " + name)
        # GitHub documents empty starter assets after a failed upstream upload.
        # Only clean up such an incomplete asset on this exact unpublished draft.
        if asset["state"] == "starter" and asset["size"] == 0 and current["draft"]:
            run("gh", "api", "--method", "DELETE", f"{base}/assets/{asset['id']}")
            print("Removed incomplete empty upload", name)
            continue
        require(asset["state"] == "uploaded" and (asset["size"], asset["digest"]) == wanted[name],
                "Existing asset differs: " + name)
        result[name] = asset
    return current, result


release, uploaded = inspect()
for name in sorted(wanted.keys() - uploaded.keys()):
    require(release["draft"], "Refusing to modify a published release")
    token = capture("gh", "auth", "token", "--hostname", "github.com").strip()
    require(re.fullmatch(r"[A-Za-z0-9_]+", token), "Unexpected token format")
    url = f"https://uploads.github.com/repos/{repo}/releases/{rid}/assets?" + urllib.parse.urlencode({"name": name})
    print("Uploading", name)
    raw = capture("curl", "--config", "-", "--fail-with-body", "--progress-bar",
                  "--connect-timeout", "30", "--max-time", "3600", "-X", "POST",
                  "-H", "Content-Type: application/octet-stream", "-H", "Accept: application/vnd.github+json",
                  "--data-binary", "@" + str(dist / name), url,
                  input='header = "Authorization: Bearer ' + token + '"\n')
    asset = json.loads(raw)
    require(asset["name"] == name and asset["state"] == "uploaded" and
            (asset["size"], asset["digest"]) == wanted[name], "Upload verification failed: " + name)
    print("PASS: uploaded", name)

release, uploaded = inspect()
require(set(uploaded) == set(wanted), "Missing release assets")
# If a tag exists already it must identify this exact source revision.
try:
    existing = api(f"repos/{repo}/commits/{tag}")
except subprocess.CalledProcessError:
    # A draft can have no Git tag yet. Check via the explicit ref endpoint,
    # and rely on the validated target_commitish for creation.
    existing = None
if existing is not None:
    require(existing["sha"] == pin, "Existing tag points to different source")
if release["draft"]:
    release = validate(api(f"{base}/{rid}", "PATCH", {"draft": False, "prerelease": False, "make_latest": "true"}))
require(not release["draft"], "Release remains draft")
require(api(f"repos/{repo}/commits/{tag}")["sha"] == pin, "Published tag revision differs")
require(api(base + "/latest")["tag_name"] == tag, "Stable release is not latest")
print("PUBLISHED:", release["html_url"])
