FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS firewall-builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY docker/firewall/main.go docker/firewall/main_test.go ./
RUN CGO_ENABLED=0 go test main.go main_test.go \
    && if [ "$TARGETARCH" = "arm" ]; then export GOARM="${TARGETVARIANT#v}"; fi \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w" -o /out/npm-firewall-agent main.go

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS updater-builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY docker/updater/*.go ./
RUN GO111MODULE=off CGO_ENABLED=0 go test -v . && \
    if [ "$TARGETARCH" = "arm" ]; then export GOARM="${TARGETVARIANT#v}"; fi && \
    GO111MODULE=off CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w -X main.targetVariant=$TARGETVARIANT" -o /out/npm-improved-updater .

# Use the current NGINX security baseline directly, not an older NPMi image.
# Preserve the current Node runtime and pinned Yarn toolchain.
FROM node:24.22.1-bookworm-slim AS patched-node

# Build the control plane using the current security-patched Go version.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS patched-controlplane
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY controlplane/go.mod ./
COPY controlplane/*.go ./
RUN CGO_ENABLED=0 go test ./...
RUN set -eux; \
    if [ "$TARGETARCH" = "arm" ] && [ -n "${TARGETVARIANT:-}" ]; then export GOARM="${TARGETVARIANT#v}"; fi; \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
      go build -trimpath -ldflags="-s -w" -o /out/npm-improved-control-plane .; \
    go version -m /out/npm-improved-control-plane | grep -F 'go1.27.4'

# Build GeoIP2 for the *same* NGINX core so that the NPMi configuration
# and optional MaxMind/stream integrations do not load an incompatible .so.
FROM debian:trixie-slim AS geoip2-builder
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
      ca-certificates git build-essential libpcre2-dev libssl-dev \
      zlib1g-dev libmaxminddb-dev \
    && rm -rf /var/lib/apt/lists/*
RUN set -eux; \
    git clone --depth 1 --branch release-1.31.8 https://github.com/nginx/nginx.git /src/nginx; \
    test "$(git -C /src/nginx rev-parse HEAD)" = "140aa942711868a8daeb95810bc9a81f272ada72"; \
    git clone --depth 1 --branch 3.4 https://github.com/leev/ngx_http_geoip2_module.git /src/geoip2; \
    test "$(git -C /src/geoip2 rev-parse HEAD)" = "cbaa35461c62a99d2577e6bae3273492502d8769"; \
    cd /src/nginx; \
    ./auto/configure --with-compat --with-stream=dynamic \
      --with-http_ssl_module --with-http_v2_module --with-threads \
      --add-dynamic-module=/src/geoip2; \
    make -j2 modules; \
    test -s objs/ngx_http_geoip2_module.so; \
    test -s objs/ngx_stream_geoip2_module.so

FROM --platform=$BUILDPLATFORM node:24.22.1-bookworm AS frontend-builder
RUN apt-get update && apt-get install -y --no-install-recommends jq && rm -rf /var/lib/apt/lists/*
ENV NODE_ENV=development NODE_OPTIONS=--openssl-legacy-provider
WORKDIR /build/frontend
COPY frontend/package.json frontend/yarn.lock ./
RUN test "$(node -v)" = v24.22.1 && test "$(yarn --version)" = 1.22.22 && yarn install --frozen-lockfile --non-interactive --network-timeout 180000
COPY frontend/ ./
ARG BUILD_VERSION
RUN node -e 'const fs=require("node:fs");const p=require("./package.json");p.version=process.env.BUILD_VERSION;fs.writeFileSync("package.json",JSON.stringify(p,null,2)+"\n");'
RUN yarn locale-compile && yarn vitest run src/pages/Settings/Firewall.test.ts src/modules/instanceFirewallVisibility.test.ts src/hooks/useReleaseChannel.test.tsx src/modules/copyText.test.ts && yarn build

# Clean runtime: NGINX is installed once by its upstream image. The app
# filesystem, dependencies and binaries are assembled from current source.
FROM nginx:1.31.8-trixie
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETPLATFORM
ARG BUILD_VERSION
ARG BUILD_COMMIT
ARG BUILD_DATE
ENV SUPPRESS_NO_CONFIG_WARNING=1 \
    S6_BEHAVIOUR_IF_STAGE2_FAILS=1 \
    S6_CMD_WAIT_FOR_SERVICES_MAXTIME=0 \
    S6_FIX_ATTRS_HIDDEN=1 \
    S6_KILL_FINISH_MAXTIME=10000 \
    S6_VERBOSITY=1 \
    NODE_ENV=production \
    NODE_OPTIONS="--openssl-legacy-provider" \
    NPM_BUILD_VERSION="${BUILD_VERSION}" \
    NPM_BUILD_COMMIT="${BUILD_COMMIT}" \
    NPM_BUILD_DATE="${BUILD_DATE}" \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    CURL_CA_BUNDLE=/etc/ssl/certs/ca-certificates.crt \
    PATH="/opt/certbot/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

# Keep the existing Certbot dependency set supplied by the local release
# builder. No previous application image is part of this build graph.
RUN --mount=type=bind,source=docker/scripts/install-s6,target=/tmp/install-s6,readonly \
    --mount=type=bind,from=npmi_certbot,source=requirements.txt,target=/tmp/certbot-requirements.txt,readonly \
    set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
      apache2-utils bash ca-certificates curl figlet jq libcap2-bin \
      libaugeas0 libffi-dev libssl-dev libmaxminddb-dev libstdc++6 \
      logrotate moreutils nftables openssl procps rsync \
      python3 python3-dev python3-venv make gcc g++ git pkg-config \
      tzdata unzip wget xz-utils gettext; \
    python3 -m venv /opt/certbot; \
    /opt/certbot/bin/python -m pip install --no-cache-dir -r /tmp/certbot-requirements.txt; \
    /opt/certbot/bin/python -m pip check; \
    ln -sf /opt/certbot/bin/certbot /usr/bin/certbot; \
    ln -sf /usr/bin/python3 /usr/bin/python; \
    certbot --version; \
    bash /tmp/install-s6 "$TARGETPLATFORM"; \
    rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*; \
    mkdir -p /data /etc/letsencrypt /var/lib/logrotate /var/www/html; \
    rm -f /etc/nginx/conf.d/default.conf; \
    printf 'fs.file-max = 65535\n' > /etc/sysctl.conf

COPY --from=patched-node /usr/local/bin/node /usr/local/bin/node
COPY --from=patched-node /opt/yarn-v1.22.22 /opt/yarn-v1.22.22
COPY --from=patched-node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm
COPY --from=patched-node /usr/local/include/node /usr/local/include/node
COPY --from=patched-controlplane /out/npm-improved-control-plane /usr/local/bin/npm-improved-control-plane
COPY --from=firewall-builder /out/npm-firewall-agent /usr/local/bin/npm-firewall-agent
COPY --from=updater-builder /out/npm-improved-updater /usr/local/bin/npm-improved-updater
COPY --from=geoip2-builder /src/nginx/objs/ngx_http_geoip2_module.so /src/nginx/objs/ngx_stream_geoip2_module.so /usr/lib/nginx/modules/
COPY docker/rootfs/ /
WORKDIR /app
COPY backend/ /app/
COPY --from=frontend-builder /build/frontend/dist/ /app/frontend/
COPY frontend/public/images/npm-improved-logo.webp /app/assets/npm-improved-logo.webp

RUN set -eux; \
    ln -sf /opt/yarn-v1.22.22/bin/yarn /usr/local/bin/yarn; \
    ln -sf /opt/yarn-v1.22.22/bin/yarnpkg /usr/local/bin/yarnpkg; \
    ln -sf /usr/local/lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm; \
    ln -sf /usr/local/lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx; \
    test "$(node -p 'process.versions.node')" = 24.22.1; \
    test "$(yarn --version)" = 1.22.22; \
    mkdir -p /etc/nginx/modules; \
    printf '%s\n' \
      'load_module /usr/lib/nginx/modules/ngx_http_geoip2_module.so;' \
      'load_module /usr/lib/nginx/modules/ngx_stream_geoip2_module.so;' \
      > /etc/nginx/modules/20-geoip2.conf; \
    setcap 'cap_net_bind_service=+ep' /usr/local/bin/npm-improved-control-plane; \
    setcap 'cap_net_bind_service=+ep' /usr/sbin/nginx; \
    getcap /usr/local/bin/npm-improved-control-plane /usr/sbin/nginx | grep -F cap_net_bind_service; \
    nginx -v 2>&1 | grep -F 'nginx/1.31.8'; \
    chmod 0755 /etc/s6-overlay/s6-rc.d/firewall/run /etc/s6-overlay/s6-rc.d/updater/run; \
    chmod 0644 /etc/logrotate.d/nginx-proxy-manager; \
    rm -f /etc/nginx/conf.d/dev.conf /etc/nginx/conf.d/production.conf \
      /etc/s6-overlay/s6-rc.d/user/contents.d/frontend; \
    npm_config_nodedir=/usr/local yarn install --frozen-lockfile; \
    node -e 'const fs=require("node:fs");const p=require("./package.json");p.version=process.env.NPM_BUILD_VERSION;fs.writeFileSync("package.json",JSON.stringify(p,null,2)+"\n");'; \
    node --input-type=module -e 'import fs from "node:fs"; import { builtinDefaultSiteTemplate } from "./lib/default-site-template.js"; fs.writeFileSync("/var/www/html/index.html", builtinDefaultSiteTemplate({ includeNode: false }), { mode: 0o644 });'; \
    node --test --test-concurrency=1 test/analytics-*.test.js test/proxy-analytics*.test.js test/node-analytics.test.js test/node-stream-analytics.test.js test/host-traffic-intelligence.test.js test/instance-security-policy.test.js test/default-site-template.test.js test/release-versions.test.js test/update-channels.test.js; \
    yarn cache clean

EXPOSE 80 81 443
VOLUME ["/data"]
STOPSIGNAL SIGTERM
ENTRYPOINT ["/init"]
CMD []
LABEL org.label-schema.license="MIT" \
      org.opencontainers.image.title="NPM Improved" \
      org.opencontainers.image.version="${BUILD_VERSION}" \
      org.opencontainers.image.revision="${BUILD_COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source="https://github.com/gigabytegrove/npm-improved" \
      io.gigabytegrove.npmi.deployment="self-contained-host"
