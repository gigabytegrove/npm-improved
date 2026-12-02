# Passes 15–17 — decision-only recovery capability

Development branch only; no pass completion or release declared.

The automatic recovery worker requires only a fenced decision reader, not a configuration writer or an authenticated operator session. It uses the managed root and executable rather than current listener configuration, because the durable intent contains the exact candidate and prior generations. NewRecoveryReader accepts an explicitly selected existing SQL pool and node identity and defers ownership/schema checks to every fenced decision. It cannot provision, migrate, or commit desired configuration.

Verification: Linux amd64, Go 1.23.2, NGINX 1.26.3. Three race-detector runs of live NGINX recovery in the reconstructed harness verified last-known-good traffic during a simulated database outage and lost commit reply, later activation of the committed generation, exactly one original write, and zero idle database reads. Five race-detector runs of the reconstructed persistence package verified SQL transaction ordering with a fixture driver, rejection of wrong node ownership, no connection access at reader construction, and no configuration mutation capability. go vet passed in both harnesses; persistence go build passed. Fixture compiler and SQL driver are not production dependencies or actual database engine qualification.

The executable Admin still requires approved driver assembly, an explicitly selected SQL pool and node identity, and service-lifecycle invocation of the worker. No automatic fallback, new exposed endpoint, release, deployment or Actions.
