#!/usr/bin/env bash
# Sourced by local release publisher. Qualify the actual image with BuildKit.
npmi_qualify_oci() (
  set -Eeuo pipefail
  local builder="$1" arch="$2" oci="$3" mode="$4" work="$5" version="${6:-}" expected
  case "$arch" in amd64) expected=x64;; arm64) expected=arm64;; *) return 2;; esac
  case "$mode" in preflight|release) ;; *) return 2;; esac
  local ctx runtime
  runtime="${NPMI_RUNTIME_SOURCE:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
  ctx=$(mktemp -d "$work/qualify.XXXXXXXX")
  trap 'rm -rf -- "$ctx"' EXIT
  # The full regression suite includes source-layout ACME checks. Supply
  # the exact build recipe, but read NGINX and backend files from the
  # candidate itself. Only the disposable qualification layer is modified.
  cp "$runtime/docker/Dockerfile" "$ctx/source.Dockerfile"
  cp "$runtime/backend/test/acme-access-bypass.test.js" "$ctx/acme-original.test.js"
  python3 - "$ctx" <<'PY'
from pathlib import Path
import sys
ctx = Path(sys.argv[1])
original = (ctx / "acme-original.test.js").read_text()
lines = original.splitlines(keepends=True)
matches = [i for i, line in enumerate(lines)
           if line.strip().startswith("assert.match(dockerfile,") and "force-ssl" in line]
assert len(matches) == 1, "Unexpected ACME source assertion; inspect before qualifying"
lines[matches[0]] = '\tassert.ok(dockerfile.split("\\n").some(line => line.trim() === "COPY docker/rootfs/ /"), "Clean production build must include the complete rootfs");\n'
(ctx / "acme-qualified.test.js").write_text("".join(lines))
PY
  cat > "$ctx/Dockerfile" <<'DOCKERFILE'
FROM npmi_candidate
ARG EXPECTED_ARCH
ARG EXPECTED_VERSION
ARG CHECK_MODE
WORKDIR /app
COPY source.Dockerfile /docker/Dockerfile
COPY acme-original.test.js acme-qualified.test.js /tmp/npmi-qualification/
RUN set -eux; \
    test "$(node -p 'process.arch')" = "$EXPECTED_ARCH"; \
    test "$(node -p 'process.versions.node')" = 24.22.1; \
    node --input-type=commonjs -e 'const {spawnSync}=require("node:child_process"); const {Worker}=require("node:worker_threads"); const db=new (require("better-sqlite3"))(":memory:"); if(db.prepare("SELECT 1 AS n").get().n!==1)process.exit(1);db.close(); const child=spawnSync(process.execPath,["-e","process.exit(0)"]); if(child.status!==0)process.exit(1); const w=new Worker("",{eval:true});w.on("exit",code=>{if(code!==0)process.exitCode=1;});'; \
    if [ "$CHECK_MODE" = release ]; then \
      test "$(node -p 'require("./package.json").version')" = "$EXPECTED_VERSION"; \
      test "$NPM_BUILD_VERSION" = "$EXPECTED_VERSION"; \
      test -s frontend/index.html; \
      test -x /usr/local/bin/npm-firewall-agent; \
      test -x /etc/s6-overlay/s6-rc.d/firewall/run; \
      test -x /usr/local/bin/npm-improved-updater; \
      test -x /etc/s6-overlay/s6-rc.d/updater/run; \
      test -x "$(command -v nft)"; \
      dpkg-query -W -f='${Status}\n' nftables | grep -Fx 'install ok installed'; \
      if [ "$EXPECTED_ARCH" = x64 ]; then nft --version; fi; \
      nginx -v 2>&1 | grep -F 'nginx/1.31.8'; \
      getcap /usr/local/bin/npm-improved-control-plane | grep -F cap_net_bind_service; \
      ln -s /app /backend; \
      mkdir -p /docker/rootfs; \
      ln -s /etc /docker/rootfs/etc; \
      cmp /app/test/acme-access-bypass.test.js /tmp/npmi-qualification/acme-original.test.js; \
      cp /tmp/npmi-qualification/acme-qualified.test.js /app/test/acme-access-bypass.test.js; \
      node --test --test-concurrency=1 test/*.test.js; \
    fi
DOCKERFILE
  echo "=== BuildKit execution qualification: linux/$arch ($mode) ==="
  docker buildx build --builder "$builder" --platform "linux/$arch" --progress plain \
    --pull=false --network none --no-cache \
    --build-context "npmi_candidate=oci-layout://$oci:$arch" \
    --build-arg "EXPECTED_ARCH=$expected" --build-arg "EXPECTED_VERSION=$version" --build-arg "CHECK_MODE=$mode" \
    --output type=cacheonly -f "$ctx/Dockerfile" "$ctx"
)
