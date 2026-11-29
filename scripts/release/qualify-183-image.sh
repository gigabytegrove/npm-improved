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
  cat > "$ctx/Dockerfile" <<'DOCKERFILE'
FROM npmi_candidate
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
      test -x /usr/local/bin/npm-firewall-agent; \
      test -x /etc/s6-overlay/s6-rc.d/firewall/run; \
      test -x /usr/local/bin/npm-improved-updater; \
      test -x /etc/s6-overlay/s6-rc.d/updater/run; \
      test -x "$(command -v nft)"; \
      dpkg-query -W -f='${Status}\n' nftables | grep -Fx 'install ok installed'; \
      if [ "$EXPECTED_ARCH" = x64 ]; then nft --version; fi; \
      nginx -v 2>&1 | grep -F 'nginx/1.31.8'; \
      getcap /usr/local/bin/npm-improved-control-plane | grep -F cap_net_bind_service; \
      node --test --test-concurrency=1 test/analytics-*.test.js test/proxy-analytics*.test.js test/node-analytics.test.js test/node-stream-analytics.test.js test/host-traffic-intelligence.test.js test/instance-security-policy.test.js test/default-site-template.test.js test/release-versions.test.js test/update-channels.test.js; \
    fi
DOCKERFILE
  echo "=== BuildKit execution qualification: linux/$arch ($mode) ==="
  docker buildx build --builder "$builder" --platform "linux/$arch" --progress plain \
    --pull=false --network none --no-cache \
    --build-context "npmi_candidate=oci-layout://$oci:$arch" \
    --build-arg "EXPECTED_ARCH=$expected" --build-arg "EXPECTED_VERSION=$version" --build-arg "CHECK_MODE=$mode" \
    --output type=cacheonly -f "$ctx/Dockerfile" "$ctx"
)
