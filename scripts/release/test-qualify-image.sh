#!/usr/bin/env bash
set -Eeuo pipefail
source "$(dirname "$0")/qualify-image.sh"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export work
# Exercise arguments, Dockerfile contents and failure propagation without Docker.
docker() {
  [[ "$1 $2" == 'buildx build' ]]
  local a args="$*" path="${@: -1}"
  [[ "$args" == *'--platform linux/arm64'* && "$args" == *'EXPECTED_ARCH=arm64'* && "$args" == *'--output type=cacheonly'* && "$args" == *'--network none'* ]]
  grep -Fq 'spawnSync(process.execPath' "$path/Dockerfile"
  grep -Fq 'dpkg-query -W' "$path/Dockerfile"
  grep -Fq 'if [ "$EXPECTED_ARCH" = x64 ]; then nft --version; fi;' "$path/Dockerfile"
  grep -Fq 'node --test --test-concurrency=1 test/analytics-*.test.js' "$path/Dockerfile"
  [[ "$args" == *'CHECK_MODE=release'* && "$args" == *'EXPECTED_VERSION=1.8.2'* ]]
  [[ ! -f "$work/fail" ]]
}
npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.2
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
touch "$work/fail"
if npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.2; then exit 1; fi
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
echo 'PASS: target arguments, serialized qualification, failure propagation, temporary cleanup' 
