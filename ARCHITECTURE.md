# NPM Improved: v1.8.3 architectural contract

This contract supersedes the host-side updater model introduced in v1.4.1. Do not publish v1.8.3 until all requirements are implemented and verified.

- Standard deployment: one permanent application container named `npm-improved`, host networking, project root `/opt/npm-improved`.
- Nginx, backend, control plane, firewall, updater and scheduled maintenance run inside the application image. Docker Engine is the only required host application service; no NPMi systemd services, host-side updater executables, sidecars or migration containers.
- A full-image replacement may temporarily overlap outgoing and incoming NPMi application containers; only one may bind service ports or write persistent application state. No separate updater image. The outgoing instance must remain able to recover even if the incoming image never becomes healthy. Do not delete recovery state before qualification.
- External standalone MySQL/MariaDB and PostgreSQL updates reuse the existing Knex drivers and transactional application-table recovery. The database must be dedicated to NPMi and have no competing writers during recovery. The candidate must verify unchanged migration history and migration source before startup; shared-MySQL coordinated maintenance remains required. Preserve persistent data, certificate files, custom site settings, database configuration, users, proxy hosts, streams and NPMX identity and role. Legacy upgrade must work generally, not only on maintainer machines.
- Apply and verify firewall policy in the application; report real kernel state, specific errors and corrective action. Do not disable unrelated host filtering.
- v1.8.3 release targets: AMD64 and ARM64. ARMv7, ARMv6 and i386 are explicitly deferred to the later expansion plan. Do not advertise unbuilt architectures or ship unsupported insecure dependencies.
- Build from a clean, current upstream NGINX runtime and current source, never a previous compiled NPMi image. Keep the existing security-patched Node, NGINX and Go versions. Preserve the existing Certbot dependency set and record it with the artifacts. No redundant rootfs overlays, production test CAs or development frontend service. Target at most 35 filesystem layers for the clean images; verify the actual artifact.
- Release builds and tests run on authorized local infrastructure; GitHub Actions are prohibited. A disposable runtime qualification daemon is test infrastructure only; do not use VFS or mount the production Docker socket into it.
- No new features or unrelated redesign. Branded built-in default site is explicitly approved; existing custom modes are preserved.

## Release gates (not yet satisfied)

1. Fresh installation, one permanent container, correct path and host networking.
2. Embedded update and reinstall, actual full image replacement, failed download, failed startup, interrupted update and tested rollback.
3. Legacy upgrade and cleanup across v1.4.0, v1.4.1, v1.7.x, v1.8.x; preserve all data and NPMX roles. Exercise SQLite, standalone external databases and existing bundled database services. Legacy bridge database listeners may be remapped to loopback; do not expose database ports publicly.
4. Remote management, HTTP and HTTPS traffic; actual active firewall packet filtering and third-party firewall coexistence.
5. Native runtime checks and release archives for every advertised platform.
6. Local build evidence, immutable release publication, no GitHub Actions.

A source commit is not a qualified release. Keep the published v1.8.2 release untouched until these gates pass.
