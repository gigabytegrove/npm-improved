# Passes 15–17 — health generation handoff

Development branch only. This does not declare passes 15–17 complete.

- Preserve the exact canonical desired configuration when cloning nil and empty slices, including stream pools and upstream header settings.
- Prepare a new health generation before an authorized coordinated operator save. Preserve derived exclusions only for the same stable binding ID and identical probe target that remains eligible for health management.
- Retire the old session only after database and NGINX activation verification. Old callbacks cannot modify the replacement generation.
- New observations begin unknown, with effective eligibility taken from verified routing. A qualifying probe can restore eligibility without a desired-state database write.
- A failed save leaves a verified old session usable; conflict, pending recovery or inability to verify it marks it uncertain.

## Verification

Executed on Linux amd64, Go 1.23.2, NGINX 1.26.3: three race-detector runs of the reconstructed routing/health harness, plus go vet and go build. New tests cover eight binding identity cases, derived-state input rejection, canonical clone equality and copy independence, denied and successful coordinated save, stale callback rejection, real primary/backup HTTP traffic and probe-triggered recovery without a database revision change.

The tested handoff sources and test are checked against repository blob hashes before publication. The harness contains copied production transaction and monitoring logic, fixture configuration types and compiler, and a fixture activation store. The full repository compiler, approved SQL drivers, Admin assembly, actual lifecycle scheduling and native qualification remain unverified. No Actions, releases, deployments or dependency changes.

## Integration boundary

SaveOperator expects the numeric database revision as the session's operator revision. Its caller must supply authoritative stable identities, resource-level authorization and destructive-operation confirmation, stop the retired scheduler, start the replacement scheduler, and reconstruct the session after uncertain activation recovery. No HTTP endpoint is exposed by this change.
