# Isolated NPMi 2.0 test-node deployment candidate

This is a development qualification path, not a release image or 1.x update. No GitHub Actions, published registry image, existing-data migration, public listeners or production deployment are authorized by this manifest.

On a disposable rootful Linux Docker host, with Docker Compose v2, Buildx, Git, Python 3, curl, OpenSSL, tar, awk and internet access, run from a clean checkout:

    cd v2
    sudo bash tests/deploy-test-node.sh

The runner archives only tracked v2 source at the selected commit, resolves and records immutable image manifest digests, pins the Debian nginx and stream-module package versions, builds a fresh native image, and requires module integrity, full Go tests (no skipped tests), applicable race detector, vet, source/binary Go vulnerability checks and executable integration tests before creating the test container. The final image copies the tested binary. The Go vulnerability check is not a complete OS/package, base-image or release security assessment.

Each invocation creates a unique workspace under /var/tmp with private empty data, a distinct image tag and Compose project. Password entry is protected and is piped through stdin only. No existing storage, host system service or other Compose project is modified. The test node binds traffic on 127.0.0.1:18080 and HTTPS Admin on 127.0.0.1:18081; these are API test endpoints, not an approved completed browser UI. The runner refuses occupied ports, preserves evidence and stops its own test service on failed readiness. It never removes data. SSH local forwarding may be used for access without exposing Admin on the public network. Use the exact Compose stop command printed at the end.

The runtime is one container, host-networked for this Linux test, with a read-only root filesystem, one private writable data mount, bounded process count, limited capabilities and no Docker socket. Those restrictions and tmpfs mount choices are development decisions and require execution on a real target. The image is local-only and its base-image and package selections are recorded for review. No fallback to a different package version is performed if the pinned version is unavailable.

Executed in the engineering environment: Bash syntax check for the deployment and native runners; YAML parse and structural assertions for the one-service Compose manifest, read-only root, loopback bindings, capability drop and private data mount. Docker was not installed and registry/module retrieval was blocked, so Docker build, actual Compose validation, full executable integration, startup under restricted capabilities, and native architecture qualification are unverified. A successful build on one target does not qualify the other architectures or production deployment. Any failing gate must be resolved before proceeding; do not bypass it.

Remaining product requirements are tracked in the preceding pass records and authoritative requirements. This test path does not substitute for approved UI, external database engines, NPMX, active health generation integration, full account and certificate administration, or release qualification.
