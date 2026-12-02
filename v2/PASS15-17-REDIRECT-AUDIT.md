# Development integration: redirection management and committed audit

This increment connects an explicitly enabled Admin redirection-host API to the existing node-bound session store and the authorized coordinated activation transaction. It is not a release or complete first-run/login experience.

- GET and POST /api/v2/redirection-hosts; PUT and DELETE /api/v2/redirection-hosts/{id}.
- Existing session authentication, same-origin and CSRF checks, server-side role checks, revision fencing, explicit ID confirmation for deletion.
- The server derives a single-category mutation from canonical stored configuration; it does not accept an arbitrary replacement snapshot. Existing redirects without stable IDs fail closed and require a deliberate identity migration.
- Configuration revision and committed audit attribution are atomic. Audit metadata contains actor, role, node, operation, resource ID, timestamp, revision and outcome, not credentials or raw configuration. A failed audit insert aborts the transaction.
- Schema version 3 adds npmi_audit. Explicit offline development migration functions exist for schema v1 and v2; startup never migrates automatically. Resolve outstanding activation intents and back up the database before migration. No production migration workflow is supplied.
- Activation refuses a desired/active mismatch, including derived health differences, until the health handoff is integrated into the operator service.
- Development opt-in requires NPMI_ADMIN_ORIGIN, an existing configured SQLite node and explicit NPMI_HTTP_BIND/NPMI_HTTP_PORT. Optional NPMI_HTTPS_BIND/NPMI_HTTPS_PORT and NPMI_STREAM_MODULE must match the existing runtime. No implicit credentials, provisioning or login bypass.

## Verification and limits

Local reconstructed package harnesses passed repeated race-detector tests for SQL transaction dispatch, real Python SQLite schema/audit atomicity and retention SQL, redirect lifecycle, canonical snapshots, and guarded HTTP authorization and error handling. The redirect service/runtime were compiled in the reconstructed harness with fixture implementations of unavailable full-repository pieces. The pinned CGO SQLite module and full executable could not be downloaded/built in the isolated environment. Full-repository build, actual driver-backed endpoint-to-NGINX integration, explicit migration execution using that driver, audit of rejected/failed attempts, audit search and retention scheduling, first-run/login, remaining service categories, and native platform qualification remain outstanding. No release, deployment, GitHub Actions or product UI changes.
