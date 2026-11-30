# NPMi 2.0 — Engineering pass 03: active health and verified HTTP failover

Development-only work on the approved 2.0 branch. Authoritative requirements: ../../NPMI-2.0-REQUIREMENTS.md. No new external dependencies, services, privileges or GitHub Actions.

## Requirements and implementation
- PRX-037–047: first-party bounded concurrent HTTP, HTTPS and TCP probe engine; configurable interval, timeout, failure and recovery thresholds; checks independent of customer requests; explicit observation, stale/unknown, effective eligibility and activation-error states. No redirect following, ambient HTTP proxy, insecure TLS or active UDP probes. TCP only establishes transport reachability.
- PRX-043–045/049–050/052–053: integrate HTTP multi-member health transitions into the existing Engine.Save validation and activation transaction. The adapter deep-copies the operator snapshot, binds backend IDs to indices in that immutable snapshot, preserves configured weights and primary/backup roles, marks excluded members down, and renders an HTTP 503 response for the main location when every member is excluded. Other hosts and independently configured custom locations remain operational. Probes continue during an outage. The operator revision and current generated configuration revision are distinct; stale or uncertain activation cannot overwrite a newer operator configuration or be presented as verified.
- PRX-004–006: activation success requires the existing verified transaction; on failure, the adapter only reports the prior configuration unchanged after checking the exact old generated configuration, live revision, and absence of a pending rollback journal. Otherwise it marks the outcome unverified and requires reconciliation.
- PRX-098–104 partial: TCP probe primitive only; no stream forwarding or health-driven stream activation claim.
- Single-backend ordinary hosts can be probed in this adapter; observation alone does not invent a failover destination. Production policy integration for single destinations, administratively disabled pool members, and persistent runtime eligibility remains outstanding.

## Executed local verification
Linux/amd64, Go 1.23.2, NGINX 1.26.3, real HTTP and TCP fixtures. Existing model.go and transaction.go restored from the branch and verified against their Git blob hashes before editing. Local module contained the health and routing implementation plus the new tests; the full root/supervisor and earlier routing test suite was not rerun in this pass.

Commands from v2 (scope of local source subset as noted):
    go test -race -count=3 -v ./...
    go vet ./...
    go build ./...

Six test groups passed on each of three consecutive runs (18 group executions). Five health groups cover threshold transitions, verified rollback vs uncertain activation, stale probe rejection and cancellation, TCP reachability, untrusted TLS rejection, bounded concurrent probes, redirect rejection, invalid input, and preservation of monitor state on invalid replacement. The real NGINX integration test exercises primary exclusion with no traffic sent to the excluded member, automatic backup routing, all-excluded 503 with no upstream contact, unrelated host and location continuity, automatic recovery, operator snapshot immutability, and rejection of a stale health session after a real operator revision. The final race-detector, vet and build commands passed for the tested subset. No skipped NGINX integration test in those runs.

Git blob integrity:
- health/monitor.go: 70be81f59d0aa4224d65a779a1907998b2135a83
- health/monitor_test.go: 04d7ed08445ff7c97a69b320d4b3b02802c94d75
- routing/model.go: 5fd314ba2d6dc42ad66a3cad1ff60740ab97574f
- routing/health.go: 474fed870db3e4c48d6ddc8d37a6837b3981e152
- routing/health_test.go: 53310840e18a224e214a70e73a278067e321d024

## Remaining work and limitations
The health package has a scheduler API, but production runtime/worker wiring and a dedicated scheduler lifecycle test remain outstanding. The live integration test drives probe rounds directly. HTTP health probes support strict system-trust HTTPS at the primitive layer, but a trusted successful HTTPS probe and configurable upstream TLS identity/CA/SNI policy remain to be qualified; the HTTP routing adapter deliberately uses HTTP until the approved TLS routing controls are implemented. NGINX's stream module is configured as dynamic in this local installation but its binary is absent, so TCP/UDP NGINX forwarding and stream failover could not be qualified. No substitute proxy engine or scope waiver. The 503 is NGINX's built-in fallback, not the approved branded page facility. The current adapter is not a persistent database transaction or runtime restart/reconciliation implementation; operator edits require a fresh session. Production IDs, effective eligibility reconciliation, authenticated UI/API, durable state, certificate lifecycle, resource defaults and constrained native hardware qualification remain required. Test intervals, timeout values and concurrency bounds are test settings, not approved new product defaults. All previously accepted scope remains intact; no deviations introduced. No release or deployment.
