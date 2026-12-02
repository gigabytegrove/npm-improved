#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
unset PYTHONOPTIMIZE GOOS GOARCH GOARM GOAMD64 GO386 GOPPC64 GOWASM
export PYTHONDONTWRITEBYTECODE=1
export GOTOOLCHAIN=go1.27.4 GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1
export GOPROXY=https://proxy.golang.org,direct GOSUMDB=sum.golang.org
export GOPRIVATE= GONOPROXY=none GONOSUMDB=none GOINSECURE=
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
[[ "$(uname -s)" == Linux ]] || { echo 'Linux test node required' >&2; exit 1; }
for command in git go gcc nginx python3 ps sha256sum; do
    command -v "$command" >/dev/null || { echo "Missing prerequisite: $command" >&2; exit 1; }
done
[[ -z "$(git status --porcelain --untracked-files=all)" ]] || { echo 'Clean checkout required' >&2; exit 1; }
OUT=$(mktemp -d /tmp/npmi-qualification.XXXXXXXX)
trap 'rc=$?; if ((rc)); then printf "QUALIFICATION FAILED (exit %s); evidence: %s\n" "$rc" "$OUT" >&2; fi' EXIT
exec > >(tee "$OUT/qualification.log") 2>&1
printf 'Evidence: %s\n' "$OUT"
git rev-parse HEAD | tee "$OUT/commit.txt"
go version | tee "$OUT/go-version.txt"
nginx -V 2>&1 | tee "$OUT/nginx-version.txt"
gcc --version | tee "$OUT/compiler.txt"
uname -a | tee "$OUT/kernel.txt"
go env GOHOSTOS GOHOSTARCH GOOS GOARCH CGO_ENABLED CC | tee "$OUT/go-env.txt"
[[ "$(go env GOHOSTARCH)" == "$(go env GOARCH)" && "$(go env GOOS)" == linux ]]
go mod download
go mod verify
go list -m -json all > "$OUT/modules.json"
go list -deps -tags sqlite_omit_load_extension ./... > "$OUT/packages.txt"
flags=()
case "$(go env GOARCH)" in
    amd64|arm64|ppc64le|s390x) flags=(-race);;
    arm) printf 'Race detector unavailable for Linux ARM; native ordinary tests only\n' | tee "$OUT/race-limitation.txt";;
    *) echo 'Unapproved native architecture' >&2; exit 1;;
esac
go test -tags sqlite_omit_load_extension "${flags[@]}" -count=1 -timeout=25m -json ./... | tee "$OUT/go-tests.jsonl"
python3 - "$OUT/go-tests.jsonl" <<'PY'
import json, sys
skipped = []
for line in open(sys.argv[1], encoding='utf-8'):
    item = json.loads(line)
    if item.get('Action') == 'skip' and item.get('Test'):
        skipped.append(item['Package'] + ':' + item['Test'])
if skipped:
    raise SystemExit('Required test(s) skipped: ' + ', '.join(skipped))
PY
go vet -tags sqlite_omit_load_extension ./...
go build -tags sqlite_omit_load_extension -trimpath -buildvcs=true -o "$OUT/npmi" .
go version -m "$OUT/npmi" | tee "$OUT/binary-modules.txt"
sha256sum "$OUT/npmi" | tee "$OUT/npmi.sha256"
# Qualification tooling, not an application runtime dependency.
mkdir -m 700 "$OUT/tools"
GOFLAGS= GOBIN="$OUT/tools" go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
"$OUT/tools/govulncheck" -tags sqlite_omit_load_extension ./... | tee "$OUT/vulnerability-source.txt"
"$OUT/tools/govulncheck" -mode binary "$OUT/npmi" | tee "$OUT/vulnerability-binary.txt"
for test in tests/runtime.py tests/readiness_recovery.py tests/startup_recovery.py tests/test_node.py; do
    python3 "$test" "$OUT/npmi"
done
[[ -z "$(git status --porcelain --untracked-files=all)" ]] || { echo 'Qualification modified source checkout' >&2; exit 1; }
printf 'PASS: native development qualification for %s\n' "$(cat "$OUT/commit.txt")" | tee "$OUT/PASS"
printf 'Executable and evidence: %s\n' "$OUT"
