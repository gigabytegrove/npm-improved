# Authorized activation writer fence — continuation of passes 15–17

The request-scoped SQL service adapter now holds the same owner writer fence across persistent authorization, expected-revision validation, journaled NGINX activation, authorization recheck and database commit. The routing engine selects this method for the SQL adapter rather than relying on separate preflight and commit locks. A competing application revocation committed before acquiring this fence denies activation; a competing revocation cannot commit while the writer fence is held. No database call is permitted inside the traffic-stage callback.

Accepted operations have a bounded context independent of browser disconnect (six times the configured engine timeout). An already canceled request is rejected. Failed or ambiguous commits after successful staging are reconciled against a fenced database read. Failed activation restores the prior generation and retains recovery evidence when restoration is unverified.

The fence does not make the SQL database and NGINX a single atomic resource: session expiry or loss of the DB connection after activation begins may still require rolling back candidate traffic. Actual driver locking, timeouts, transaction termination, and performance under long-running activation require qualification.

## Executed verification

Linux amd64, Go 1.23.2 and NGINX 1.26.3. The actual modified persistence activation and service adapter sources passed five race-detector runs of six database/sql transaction-order scenarios, including authorization denial, expiration, stale revision, activation failure and lost commit reply, using a deliberately test-only SQL driver. Actual routing transaction source and fenced dispatch tests passed three repeated race-detector runs including five live NGINX activation scenarios. The local routing harness used a minimal deterministic config compiler fixture and copied transaction helpers; the full repository compiler and SQL-driver integration were not executed. Go vet and build passed for reconstructed subsets. Local-only support fixtures are not committed. No release, Actions, additional dependency or UI change.

The remaining Admin assembly, supported SQL engine qualification and native architecture tests are not complete.
