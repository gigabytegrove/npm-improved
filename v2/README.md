# NPMi 2.0 — Engineering pass 01

Development-only independent Go runtime. Not a production image, installation, migration, or complete management UI. The parent directory holds 1.x reference files; none are imported by this module. Authoritative requirements: ../NPMI-2.0-REQUIREMENTS.md.

## Build and qualify locally
Linux, Go toolchain with CGO enabled, a C compiler, NGINX, Python 3.9+ and ps are required for development qualification. The approved SQLite driver is now pinned as a development dependency (see PASS15-17-ADMIN-DATABASE.md). Go 1.23.2 and NGINX 1.26.3 were available in the isolated test environment, not selected as production toolchain pins.

From v2:
    CGO_ENABLED=1 go test -tags sqlite_omit_load_extension -race -count=1 -v ./...
    CGO_ENABLED=1 go vet -tags sqlite_omit_load_extension ./...
    CGO_ENABLED=1 go build -tags sqlite_omit_load_extension -o /tmp/npmi-pass01 .
    python3 tests/runtime.py /tmp/npmi-pass01

The test supplies a disposable data root and NGINX configuration, uses ephemeral local ports, and trusts the exact bootstrap certificate. It does not change the system NGINX service.

## Implemented and observed
- FND-001–011, DEP-056–059/062: separate Go Admin and NGINX processes under a first-party Go supervisor; bounded exponential retry, independent recovery, signal forwarding, child reaping loop.
- DEP-032/034/036, DEP-038–041: independent Admin listener default :81, validated IP binding/port and explicitly trusted IPv4/IPv6 addresses/CIDRs. Empty allowlist trusts loopback only; forwarded headers not trusted.
- DEP-044–045/047/049: Go-served HTTPS default, persistent private self-signed bootstrap PEM, SHA-256 fingerprint logged, explicit HTTP warning, no downgrade or overwrite of invalid material.
- ADM-031 partial: /healthz reports process presence or backoff/unknown and explicitly labels traffic health unverified. This is a diagnostic, NOT a production readiness check or authenticated Admin UI.

## Local evidence (2026-11-30)
- go test -race -count=1 -v ./...: five test groups passed.
- go vet and go build succeeded.
- Real NGINX test: Admin PID unchanged and HTTPS diagnostic available during NGINX crash; independent NGINX restart restored HTTP fixture.
- Admin crash: NGINX PID unchanged, 20 consecutive HTTP fixture probes succeeded, Admin recovered with the same TLS trust.
- Invalid NGINX config on restart: Admin remains accessible reporting degraded process status.
- SIGTERM: supervisor exits orderly.
- Test harness initially failed to enumerate Go-spawned processes using /proc task children; corrected to use ps --ppid and reran successfully.
- Runtime test is Linux/amd64 only, not native Docker PID 1, full authenticated UI, proxy traffic feature, or multiarchitecture qualification.

## Outstanding work and limitations
No real authentication, database, Admin UI, generated routing, ACME issuance, privileges, Compose/installer, release artifact, or production migration in this pass. No mock administrative endpoints. The diagnostic must not be treated as an authenticated administration implementation. Full PID 1 orphan/worker cleanup, stale-status failure handling, TLS identity/expiry/renewal, custom certificates, storage mount and filesystem portability, non-root privilege separation, native architecture support and real readiness verification are outstanding. Temporary development settings (explicit data root and NGINX configuration, retry cap 32s, 10s shutdown, 1-year bootstrap cert) are engineering parameters, not newly approved release defaults. No release platform or requirement is waived.

Approved design artifact SHA-256: 5bea2044949aace8be87ecc6d730f26ec752da6609ec8750492f981cb6eb286e (NPMi-2.0-Q062-revision-9.html).
Approved wordmark SHA-256: e235c9cb294d7cf4b7a5426224621ac2dcdd96017d6ffe29fbb8051e074672a8 (NPMi-wordmark-candidate.svg).
The conversation artifacts must be retained verbatim before UI engineering; no substitute design is authorized.

GOV-004: no deviation implemented or authorized. Material unapproved dependency/architecture decisions must be presented for owner confirmation before adoption. No GitHub Actions, no releases, no changes to 1.x branches.
