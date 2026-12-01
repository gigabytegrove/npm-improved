# NPMi 2.0 — Pass 15–17 integration work (partial)

This commit extends the Pass 15 baseline, not a declaration that Passes 15, 16 or 17 are complete.

- Carries action-bound authenticated identity from the existing HTTP guard to operation handlers. Raw cookie and CSRF tokens are not placed in the identity context.
- Introduces a service activation adapter that rechecks current session identity and the persisted role, epoch, enablement and expiration before NGINX mutation and again inside the fenced configuration commit. Existing issue/revoke/prune session writers now share the owner writer fence already used by renewal and factor operations. Reconciliation remains independent of a revoked operator session.
- Adds a bounded, single-attempt recovery loop and an Engine adapter that can reconcile an existing durable activation intent without replaying a commit. Idle polling does not access the database or take the transaction lock. Reports contain categorical status only; idle is not a readiness assertion.
- Preserves the existing activation ordering (candidate activation precedes database commit); a denial occurring after preflight can therefore require rollback of a briefly active candidate. The public resource-specific operation boundary and its fault tests remain necessary before exposing an operator route.

## Executed evidence

Linux amd64 Go 1.23.2: reconstructed identity, persistence and recovery-loop subset. Original identity/policy.go and persistence/schema.go matched the repository blob hashes. The unchanged factor DDL function was copied to a local-only file. The six new top-level test groups passed five race-detector runs; the three recovery-loop groups also passed ten earlier race-detector runs. go vet and go build passed for that subset. The SQL regression executes the actual SQLite DDL, authorization predicate, writer fence and configuration SQL using Python's real SQLite engine, including both committed and rolled-back competing revocations. The constructor test does not execute a database driver. No GitHub Actions.

The exact tested blobs for identity/http.go, identity/request.go, identity/request_test.go, persistence/activation.go, persistence/service_activation.go, persistence/service_activation_test.go, routing/recovery_loop.go and routing/recovery_loop_test.go were compared with the staged Git tree and matched.

## Remaining

Direct repository checkout and module retrieval were unavailable due to DNS/network restrictions. The existing session-writer edits and coordinated routing hook were inspected, not compiled in the local subset. New live NGINX integration tests for automatic recovery and denial before/at commit are supplied but have not yet executed against the full routing package. The recovery loop is not invoked by the Admin process yet; the approved database driver assembly, resource-specific authorization, health state handoff, end-to-end Admin Save, full branch regression, SQLite/MySQL/MariaDB Go driver qualification, filesystem failure and native platform matrix remain outstanding. No UI or release change, no new product dependency, no production deployment, no scope deviation.
