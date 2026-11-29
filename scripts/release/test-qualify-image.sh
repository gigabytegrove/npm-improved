#!/usr/bin/env bash
set -Eeuo pipefail
source "$(dirname "$0")/qualify-183-image.sh"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export work
# Exercise arguments, Dockerfile contents and failure propagation without Docker.
docker() {
  [[ "$1 $2" == 'buildx build' ]]
  local a args="$*" path="${@: -1}"
  [[ "$args" == *'--platform linux/arm64'* && "$args" == *'EXPECTED_ARCH=arm64'* && "$args" == *'--output type=cacheonly'* && "$args" == *'--network none'* ]]
  grep -Fq 'spawnSync(process.execPath' "$path/Dockerfile"
  grep -Fq 'node --test --test-concurrency=1 test/*.test.js' "$path/Dockerfile"
  grep -Fq 'cmp /app/test/acme-access-bypass.test.js' "$path/Dockerfile"
  grep -Fq 'COPY docker/rootfs/ /' "$path/acme-qualified.test.js"
  test -s "$path/source.Dockerfile"
  test -s "$path/acme-original.test.js"
  [[ "$args" == *'CHECK_MODE=release'* && "$args" == *'EXPECTED_VERSION=1.8.3'* ]]
  [[ ! -f "$work/fail" ]]
}
npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.3
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
touch "$work/fail"
if npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.3; then exit 1; fi
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
echo 'PASS: target arguments, serialized qualification, failure propagation, temporary cleanup' 
