# Pass 12: explicit SQLite lifecycle

Development only. Adds explicit empty-database provisioning and transactional upgrade from the unreleased development schema v1 to v2. Neither is invoked by an ordinary connection open. No migration of production NPMi 1.x data is implied.

- Provisioning checks foreign-key enforcement on its transaction connection, rejects any existing application objects, then creates schema, node ownership, initial configuration and administrator in one transaction.
- Setup accepts a precomputed password verifier; approved verifier generation and authorization remain caller responsibilities.
- Upgrade checks expected node and version, obtains a write lock, checks original table queries, adds factor tables, and updates version in the same transaction. Accounts, sessions, configuration and revisions are not reset. Factor policy defaults off.
- Failed DDL or seed operations roll back. Commit errors explicitly require reconciliation rather than automatic reset.
- MySQL/MariaDB provisioning and migration remain unimplemented; external DDL can implicitly commit and requires separate recovery handling. SQLite driver, setup UI, runtime integration, password verification and 1.x import remain outstanding.

Verification: local reconstructed subset, Go 1.23.2 on linux/amd64. go test -race -count=3 ./..., go vet ./..., go build ./... passed. Fourteen top-level test groups per run, 42 group executions total (includes earlier Pass 10/11 tests). SQL lifecycle test uses Python's real SQLite library, consuming exact SQL constants and DDL; verifies rollback of partial schema and seed, ownership rejection, preservation of existing data and sessions, and default-off factor policy. Go seed validation and nil-database rejection executed. Neither positive Go database/sql call path nor approved production driver exercised. No claim of complete branch compilation. Source blob hashes verified before commit. No new dependency, workflow, production release or change to approved scope.
