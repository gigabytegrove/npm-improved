# Existing SQLite database and Admin runtime assembly

Development implementation, not a stable release or pass-completion declaration.

The actual Admin executable now starts and stops the independent database diagnostic and activation-recovery workers when the expected existing node identity is supplied as NPMI_DATABASE_NODE. The development existing-only path is NPMI_DATA_ROOT/db/npmi.sqlite3, with a 0700 database directory and private regular single-link database and sidecar files. NPMI_NGINX_CONFIG must point to the managed active.conf inside the selected data root. This is a development configuration contract, not the final guided first-run or database management UI. Ordinary startup cannot create a missing database, initialize an empty database, adopt a different node or fall back to another engine.

The approved mattn/go-sqlite3 driver candidate is pinned to v1.14.53. Upstream release notes identify bundled SQLite 3.54.1; its go.mod requires Go 1.21 and has no external required modules. The SQLite core vulnerability inventory identifies the October 2026 core defects as fixed by 3.54.0; CVE-2026-119586 concerns the separate CLI recovery pipeline, which this implementation does not invoke. The two pinned checksums were cross-checked in three public project go.sum files (drakkan/sftpgo, paketo-buildpacks/dotnet-execute, tulir/whatsmeow). The official module download and checksum service were not reachable in the local environment, so actual module integrity verification, resolved-build inspection, toolchain/container advisory scan and native qualification are still required. Qualification commands specify CGO and sqlite_omit_load_extension; the driver enforces core version at least 3.54.1 and verifies foreign keys, full synchronous writes, trusted_schema off and cell size checks on each new connection.

Upstream references:
- https://github.com/mattn/go-sqlite3/releases/tag/v1.14.53
- https://github.com/mattn/go-sqlite3/blob/v1.14.53/go.mod
- https://github.com/mattn/go-sqlite3/blob/v1.14.53/README.md
- https://www.sqlite.org/cves.html

The Admin listener remains independent. A bounded diagnostic probe checks owner and configuration metadata without reading the payload or holding the activation writer fence. The worker retains the existing fenced recovery algorithm for pending intents. Healthz reports database and activation_recovery categories without leaking database paths, driver errors or credentials. A configured but unreachable database or unresolved recovery reports HTTP 503 even if NGINX process and traffic configuration remain verified. An unconfigured legacy development fixture preserves its traffic-only diagnostic. This is not a complete authenticated Admin API or full upstream readiness check.

A real worker-exit race observed during testing was corrected: both ENOENT and ESRCH from procfs mean the recorded worker vanished; permission and I/O errors remain failures.

## Executed verification

Linux amd64, Go 1.23.2, NGINX 1.26.3. Five race-detector runs of the new driver-independent storage and Admin runtime status/configuration tests, five runs of the process-disappearance regression, and three repeated live NGINX lifecycle outage/recovery tests in a reconstructed local harness passed after correcting the procfs race and adding read-only transaction support to the fixture SQL driver. The live harness used the actual new runtime and metadata probe, existing coordinated activation and recovery sources, a test-only database/sql driver, and a minimal NGINX configuration compiler. Prior traffic remained available during outage; the committed generation became active on recovery; no duplicate commit occurred. Go vet passed on the reconstructed main/persistence subset. Local-only fixture sources are not committed. The exact tested new sources were checked against Git blob hashes.

The actual pinned driver, modified main executable, complete repository compiler and real-driver integration tests have not been built/executed here because module retrieval and full checkout remain blocked by DNS/network restrictions. New real SQLite lifecycle and real SQLite/NGINX recovery regression tests are supplied for execution with the complete source. These are not counted as passing. MySQL and MariaDB runtime connection assembly, first-run provisioning/authentication, full resource-specific CRUD and architecture qualification remain open. No GitHub Actions, production deployment, release or changes to 1.x.
