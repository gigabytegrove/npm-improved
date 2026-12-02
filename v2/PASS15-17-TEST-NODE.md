# Test-node preparation: explicit provisioning and authentication

This is development source for isolated qualification, not a release or deployment-ready declaration.

## Implemented

- Argon2id password hashing using the conditionally approved golang.org/x/crypto/argon2 v0.59.0 candidate; fixed 64 MiB, 3 iterations, 1 lane, random 16-byte salt and 32-byte output. Bounded password inputs and strict verifier parsing prevent stored parameters selecting arbitrary hashing resources. Unknown/malformed verifier authentication performs the same fixed KDF work and fails closed.
- Existing database authentication verifies node, current account, password, role, epoch and every applicable enrolled or required second factor. The session insertion checks account state again under the owner fence.
- HTTPS login/logout endpoints with exact Origin and Host validation, bounded per-peer/global attempt gate, persistent secure HttpOnly session cookies, CSRF cookie and token, current session revocation, idle renewal for ordinary redirection management, and bounded session maintenance/capacity. No default second-factor enrollment or enforcement; no public login bypass or universal password.
- Explicit setup-test-node command for an existing empty private 0700 directory, with password via stdin, private factor encryption key, initial administrator, canonical configuration and NGINX validation. A durable incomplete marker blocks normal startup after interrupted setup. Existing data cannot be overwritten.
- Native executable qualification runner and a disposable actual HTTPS API/NGINX/SQLite smoke test. No host service installation, no production traffic and no GitHub Actions.

## Dependency review and qualification limits

The selected x/crypto release requires Go 1.26.0. The candidate minimum module toolchain is therefore raised to Go 1.26.0; the native runner selects Go 1.27.4, a maintained release documented at https://go.dev/doc/devel/release. This is a development toolchain choice, not a release portability waiver. x/sys v0.50.0 is the required transitive candidate. The x/crypto go.mod graph also lists x/net v0.62.0, x/term v0.48.0 and x/text v0.44.0. Checksums were cross-checked across public repository go.sum files, not independently downloaded in this environment. Package-specific preliminary searches did not identify an Argon2id or BLAKE2b advisory; GO-2026-5024 affects x/sys/windows versions before v0.44.0. A complete resolved graph, source/binary vulnerability scan, C-library audit and native portability qualification are still mandatory. The runner uses Go checksum verification and pinned govulncheck v1.10.0; it stops on nonzero exit, including findings. This does not substitute for SQLite, NGINX, base image or toolchain CVE review.

References:
- https://github.com/golang/crypto/blob/v0.59.0/go.mod
- https://pkg.go.dev/golang.org/x/crypto@v0.59.0/argon2
- https://pkg.go.dev/vuln/GO-2026-5024
- https://pkg.go.dev/golang.org/x/vuln@v1.10.0/cmd/govulncheck

## Actual local evidence

Go 1.23.2 Linux amd64: password format and bounds tests passed five race-detector repetitions, and go vet of those two files passed. An independent Python libargon2 calculation generated the reference vector included in the new Go driver-dependent test. The qualification runner passed bash -n; the new Python smoke test passed py_compile. The exact tested parser and runner/smoke files were matched against Git blob hashes. The new Argon2-dependent Go implementation, complete executable, real SQLite authentication tests and native smoke test are NOT executed here: complete Git checkout, Go toolchain and module downloads are blocked by DNS/network restrictions. Do not count these tests as passing.

## Native test-node qualification

On a fresh disposable Linux node with Git, an existing Go launcher capable of selecting the pinned toolchain, GCC, NGINX (including required stream module), Python 3 and normal internet access, run from a clean v2 checkout:

    bash tests/qualify-native.sh

The runner stores evidence and the built binary in a unique private /tmp/npmi-qualification.* directory. A PASS file is written only after module verification, complete package tests (no skipped tests), vet, build, vulnerability checks and four executable smoke tests pass. No existing data is used. ARMv7 ordinary native testing is reported separately because its race detector is unavailable. Passing this runner on one node does not qualify all architectures, Docker, external databases or the entire product.

Still outstanding: full executable qualification and corrections, remaining service categories and integrated health handoff, first-run production guided workflow, account CRUD/TOTP enrollment/elevation/recovery UI, audit of rejected/failed actions and audit querying/retention scheduling, approved R9 UI, MySQL/MariaDB, single-container Compose deployment, native target matrix and NPMX. No release or production deployment.
