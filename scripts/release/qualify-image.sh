#!/usr/bin/env bash
# Sourced by local release publisher. Qualify the actual image with BuildKit.
npmi_qualify_oci() (
  set -Eeuo pipefail
  local builder="$1" arch="$2" oci="$3" mode="$4" work="$5" version="${6:-}" expected
  case "$arch" in amd64) expected=x64;; arm64) expected=arm64;; *) return 2;; esac
  case "$mode" in preflight|release) ;; *) return 2;; esac
  local ctx
  ctx=$(mktemp -d "$work/qualify.XXXXXXXX")
  trap 'rm -rf -- "$ctx"' EXIT
  printf 'FROM npmi_candidate\n' > "$ctx/Dockerfile"
  if [[ "$mode" == release ]]; then
    # The qualification fixture is copied only into the disposable test stage.
    # The archived release image and its source revision remain unchanged.
    if [[ ! -s "${NPMI_QUALIFICATION_TEST:-}" ]]; then
      echo 'Missing corrected Node Analytics qualification fixture' >&2
      return 1
    fi
    cp -- "$NPMI_QUALIFICATION_TEST" "$ctx/node-analytics.test.js" || return 1
    printf 'COPY node-analytics.test.js /app/test/node-analytics.test.js\n' >> "$ctx/Dockerfile"
  fi
  cat >> "$ctx/Dockerfile" <<'DOCKERFILE'
ARG EXPECTED_ARCH
ARG EXPECTED_VERSION
ARG CHECK_MODE
WORKDIR /app
RUN set -eux; \
    test "$(node -p 'process.arch')" = "$EXPECTED_ARCH"; \
    test "$(node -p 'process.versions.node')" = 24.22.1; \
    node --input-type=commonjs -e 'const {spawnSync}=require("node:child_process"); const {Worker}=require("node:worker_threads"); const db=new (require("better-sqlite3"))(":memory:"); if(db.prepare("SELECT 1 AS n").get().n!==1)process.exit(1);db.close(); const child=spawnSync(process.execPath,["-e","process.exit(0)"]); if(child.status!==0)process.exit(1); const w=new Worker("",{eval:true});w.on("exit",code=>{if(code!==0)process.exitCode=1;});'; \
    if [ "$CHECK_MODE" = release ]; then \
      test "$(node -p 'require("./package.json").version')" = "$EXPECTED_VERSION"; \
      test "$NPM_BUILD_VERSION" = "$EXPECTED_VERSION"; \
      test -s frontend/index.html; \
      test -s /usr/local/share/npmi-analytics-qualified; \
      nginx -v 2>&1 | grep -F 'nginx/1.31.8'; \
      getcap /usr/local/bin/npm-improved-control-plane | grep -F cap_net_bind_service; \
      node --test --test-concurrency=1 test/analytics-*.test.js test/proxy-analytics*.test.js test/node-analytics.test.js test/node-stream-analytics.test.js test/host-traffic-intelligence.test.js; \
    fi
DOCKERFILE
  echo "=== BuildKit execution qualification: linux/$arch ($mode) ==="
  docker buildx build --builder "$builder" --platform "linux/$arch" --progress plain \
    --pull=false --network none --no-cache \
    --build-context "npmi_candidate=oci-layout://$oci:$arch" \
    --build-arg "EXPECTED_ARCH=$expected" --build-arg "EXPECTED_VERSION=$version" --build-arg "CHECK_MODE=$mode" \
    --output type=cacheonly -f "$ctx/Dockerfile" "$ctx"
)
