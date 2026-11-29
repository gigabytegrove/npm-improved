#!/usr/bin/env bash
set -Eeuo pipefail
source "$(dirname "$0")/qualify-image.sh"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export work
export NPMI_QUALIFICATION_TEST="$work/fixture.js"
printf '// qualification fixture\n' > "$NPMI_QUALIFICATION_TEST"
# Exercise arguments, Dockerfile contents and failure propagation without Docker.
docker() {
  [[ "$1 $2" == 'buildx build' ]]
  local a args="$*" path="${@: -1}"
  [[ "$args" == *'--platform linux/arm64'* && "$args" == *'EXPECTED_ARCH=arm64'* && "$args" == *'--output type=cacheonly'* && "$args" == *'--network none'* ]]
  grep -Fq 'spawnSync(process.execPath' "$path/Dockerfile"
  grep -Fq 'node --test --test-concurrency=1 test/analytics-*.test.js' "$path/Dockerfile"
  grep -Fxq 'COPY node-analytics.test.js /app/test/node-analytics.test.js' "$path/Dockerfile"
  cmp "$NPMI_QUALIFICATION_TEST" "$path/node-analytics.test.js"
  [[ "$args" == *'CHECK_MODE=release'* && "$args" == *'EXPECTED_VERSION=1.8.1'* ]]
  [[ ! -f "$work/fail" ]]
}
npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.1
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
touch "$work/fail"
if npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.1; then exit 1; fi
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
rm -- "$NPMI_QUALIFICATION_TEST"
if npmi_qualify_oci builder arm64 "$work" release "$work" 1.8.1; then exit 1; fi
[[ -z $(find "$work" -name 'qualify.*' -print) ]]
echo 'PASS: target arguments, fixture copy, serialized qualification, failure propagation, temporary cleanup' 
