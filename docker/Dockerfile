ARG BASE_IMAGE=ghcr.io/gigabytegrove/npm-improved:v1.4.0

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

# Security runtime: use the upstream NGINX Open Source build containing the
# 2026-10-14 fixes (and subsequent 1.31.8 fixes). The inherited NPMi v1.4
# image contains OpenResty; overlaying application files alone cannot fix it.
FROM nginx:1.31.8-trixie AS patched-nginx

# Node.js 24.22.1 includes the October 21, 2026 security fixes.
# Replace the executable in the inherited application runtime, not just the
# frontend build-stage runtime. The base image's Node may be outdated.
FROM node:24.22.1-bookworm-slim AS patched-node

# Compile an updated native Go control plane instead of inheriting the
# security-outdated executable baked into the immutable v1.4.0 base.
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

# Consolidated NPM Improved v1.6.14 security image.
# Retain the legacy application and configuration baseline, but replace the
# inherited NGINX and Node.js binaries and rebuild the Go control plane.
# Every distributed architecture must pass the runtime security assertions.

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

FROM ${BASE_IMAGE}
# Fixed release baseline; do not use the preceding NPMi release as a base.
COPY docker/rootfs/ /
RUN rm -f /etc/nginx/conf.d/dev.conf /etc/nginx/conf.d/production.conf \
    && apt-get update && apt-get install -y --no-install-recommends nftables procps rsync \
    && rm -rf /var/lib/apt/lists/* \
    && chmod 0755 /etc/s6-overlay/s6-rc.d/firewall/run /etc/s6-overlay/s6-rc.d/updater/run \
    && command -v nft
COPY --from=updater-builder /out/npm-improved-updater /usr/local/bin/npm-improved-updater
COPY --from=firewall-builder /out/npm-firewall-agent /usr/local/bin/npm-firewall-agent
# The image's native privileged listener must be rebuilt with the same
# patched Go standard library. Preserve the original bind capability.
COPY --from=patched-controlplane /out/npm-improved-control-plane /usr/local/bin/npm-improved-control-plane
RUN set -eux; \
    setcap 'cap_net_bind_service=+ep' /usr/local/bin/npm-improved-control-plane; \
    getcap /usr/local/bin/npm-improved-control-plane | grep -F cap_net_bind_service
# Secure the live application Node.js runtime. The official Node executable
# is copied into the image and verified immediately, failing the build if
# runtime dependencies or the expected security version are unavailable.
COPY --from=patched-node /usr/local/bin/node /usr/local/bin/node
RUN set -eux; \
    node -v; \
    test "$(node -p 'process.versions.node')" = '24.22.1'
# Replace the actual reverse-proxy executable and its dynamic modules. This is
# deliberately distinct from the application overlay and is required for the
# 2026-10 NGINX fixes to reach running installations.
COPY --from=patched-nginx /usr/sbin/nginx /usr/sbin/nginx
COPY --from=patched-nginx /usr/lib/nginx/modules/ /usr/lib/nginx/modules/
COPY --from=geoip2-builder /src/nginx/objs/ngx_http_geoip2_module.so /usr/lib/nginx/modules/
COPY --from=geoip2-builder /src/nginx/objs/ngx_stream_geoip2_module.so /usr/lib/nginx/modules/
RUN set -eux; \
    mkdir -p /etc/nginx/modules; \
    find /etc/nginx/modules -maxdepth 1 -type f -name '*.conf' -delete; \
    printf '%s\n' 'load_module /usr/lib/nginx/modules/ngx_http_geoip2_module.so;' \
      'load_module /usr/lib/nginx/modules/ngx_stream_geoip2_module.so;' \
      > /etc/nginx/modules/20-geoip2.conf; \
    setcap 'cap_net_bind_service=+ep' /usr/sbin/nginx; \
    getcap /usr/sbin/nginx | grep -F cap_net_bind_service; \
    /usr/sbin/nginx -v 2>&1 | grep -F 'nginx/1.31.8'
ARG BUILD_VERSION
ARG BUILD_COMMIT
ARG BUILD_DATE

ENV NPM_BUILD_VERSION="${BUILD_VERSION}" \
    NPM_BUILD_COMMIT="${BUILD_COMMIT}" \
    NPM_BUILD_DATE="${BUILD_DATE}"

# This image preserves the hardened HTTP logging and s6 preparation process as well
# as the application. Copy these files into the ACTUAL runtime image.
COPY docker/rootfs/etc/nginx/nginx.conf /etc/nginx/nginx.conf
COPY docker/rootfs/etc/nginx/conf.d/include/log-proxy.conf /etc/nginx/conf.d/include/log-proxy.conf
COPY docker/rootfs/etc/nginx/conf.d/include/letsencrypt-acme-challenge.conf /etc/nginx/conf.d/include/letsencrypt-acme-challenge.conf
COPY docker/rootfs/etc/nginx/conf.d/include/force-ssl.conf /etc/nginx/conf.d/include/force-ssl.conf
COPY docker/rootfs/etc/nginx/conf.d/default.conf /etc/nginx/conf.d/default.conf
COPY docker/rootfs/etc/s6-overlay/s6-rc.d/prepare/00-all.sh /etc/s6-overlay/s6-rc.d/prepare/00-all.sh
COPY docker/rootfs/etc/s6-overlay/s6-rc.d/prepare/26-analytics.sh /etc/s6-overlay/s6-rc.d/prepare/26-analytics.sh
COPY docker/rootfs/etc/s6-overlay/s6-rc.d/prepare/20-paths.sh /etc/s6-overlay/s6-rc.d/prepare/20-paths.sh
COPY docker/rootfs/etc/s6-overlay/s6-rc.d/prepare/30-ownership.sh /etc/s6-overlay/s6-rc.d/prepare/30-ownership.sh
WORKDIR /app
COPY backend/ /app/
COPY frontend/public/images/npm-improved-logo.webp /app/assets/npm-improved-logo.webp
RUN node --input-type=module -e 'import fs from "node:fs"; import { builtinDefaultSiteTemplate } from "./lib/default-site-template.js"; fs.writeFileSync("/var/www/html/index.html", builtinDefaultSiteTemplate({ includeNode: false }), { mode: 0o644 });'
COPY --from=frontend-builder /build/frontend/dist/ /app/frontend/
RUN yarn install --frozen-lockfile \
    && node -e 'const fs=require("node:fs");const p=require("./package.json");p.version=process.env.NPM_BUILD_VERSION;fs.writeFileSync("package.json",JSON.stringify(p,null,2)+"\n");' \
    && node --test --test-concurrency=1 test/analytics-*.test.js test/proxy-analytics*.test.js test/node-analytics.test.js test/node-stream-analytics.test.js test/host-traffic-intelligence.test.js test/instance-security-policy.test.js test/default-site-template.test.js test/release-versions.test.js test/update-channels.test.js \
    && yarn cache clean \
    && rm -f /usr/local/libexec/npm-improved/update-handoff.sh

LABEL org.opencontainers.image.title="NPM Improved" \
      org.opencontainers.image.version="${BUILD_VERSION}" \
      org.opencontainers.image.revision="${BUILD_COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source="https://github.com/gigabytegrove/npm-improved" \
      io.gigabytegrove.npmi.deployment="self-contained-host"
