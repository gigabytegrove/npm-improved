## NPM Improved v1.8.2

- One NPMi application container using host networking. The existing supervised firewall agent is built into the application image; no separate firewall image is distributed.
- Integrated firewall manages only its own nftables table, protecting the management listener without a host-wide default-deny rule. Existing host firewall policy remains authoritative.
- The internal HTTP API binds to loopback in host mode.
- Both published Linux architectures are built from a fixed, checksum-verified v1.4.0 runtime baseline with the current security-patched binaries and application source. The release layer budget is 100.
- Existing configuration, certificate, database and NPMX mounts remain in place.
- SQLite requires only one container. Optional existing external or separately hosted database services are not application/firewall companions and are preserved.

### Existing installations

Do not reinstall, delete persistent storage or change NPMX roles. Before starting the first 1.8.2 update, refresh the existing native host updater to 1.8.2 using its verified release bundle. The old updater cannot perform the host-network conversion. The release is qualified on the existing secondary before promotion. Update paired nodes individually, retaining the primary role. Nonstandard host-port remaps and custom network configurations require explicit review rather than silently changing ports.

### Fresh installations

Use the single-container deployment template in deploy/compose.yaml. Native Linux Docker host networking and NET_ADMIN are required. TCP 80 and 443 are fixed; the admin listener is configurable. Existing host firewall controls are not replaced.

v1.8.1 is withdrawn; do not install or republish it.
