# NPMi 2.0 — Engineering pass 02

Date: 2026-11-30. Development only; not a release or production deployment.

Authoritative requirements: ../../NPMI-2.0-REQUIREMENTS.md. This package is a new first-party Go implementation. No legacy application imports, additional Go module dependencies, permanent services, or GitHub Actions.

## Scope and evidence

- PRX-001–007 (partial): private file-layer transaction engine, exclusive lock, optimistic revision check, validation of the entire generated candidate with real NGINX, atomic file replacement and durable rollback record. Observe the actual loaded configuration revision via private Unix socket on separate connections; check prior worker generation is draining before accepting activation. A failed reload restores the prior file and attempts verified rollback; failed/uncertain rollback leaves actionable recovery state. Recover conservatively restores a pending journal before mutation. No user-facing draft/apply queue. Database coordination, automatic startup recovery orchestration, API authorization, and comprehensive end-to-end verification remain outstanding.
- PRX-008–010/016/025–029/032–036/085–090 (partial): typed HTTP proxy, multiple names, dedicated redirects and 404 hosts, literal custom location prefix and replacement, upstream pools and native round robin/least connections/IP hash/backup/passive failure parameters, WebSocket directive generation. Field validation rejects malformed names/addresses/ports, exact duplicate enabled hostnames and duplicate backend addresses, unsupported algorithm/status and incompatible backup combinations, unsafe directive-bearing values, and direct redirect self-loops. Forwarding fixture confirmed replacement of an untrusted X-Forwarded-For value. Full trusted-proxy controls and feature-combination validation remain outstanding.
- This package has deliberately not been exposed as an administrative endpoint or connected to the supervisor. It is not a complete host-management implementation. The configuration model and generated test configuration are not the final persisted schema or approved release defaults.

## Executed locally

Environment: Linux/amd64, Go 1.23.2, NGINX 1.26.3, actual isolated NGINX worker processes and HTTP backends. No production processes, containers or data modified.

From v2:
    go test -count=3 -v ./routing
    go test -race -count=1 ./...
    go vet ./...
    go build ./...

Results: three consecutive routing runs passed after correcting activation race. Final race-detector run passed for both root and routing packages; static analysis and build passed. TestRejectInvalid exercised eleven invalid-input cases. TestLiveTransactions exercised multi-name routing, custom path/query replacement, spoofed forwarding header replacement, 404/default fixture responses, 308 path/query-preserving redirect, two-backend round-robin distribution, stale revision rejection, real NGINX candidate-validation failure, injected reload failure with actual verified rollback, simulated interrupted transaction state with actual recovery, passive primary/backup failover, disabling and deleting a host. The original test failed because the new revision could answer before an old worker stopped accepting requests; the implementation now observes old-worker shutdown and multiple revision responses before success. Full long-lived-connection and high-concurrency qualification remain required.

Verified Git blob hashes of the exact tested source:
- model.go: 2a3c6fe6361710e14d5ce710bda9ff202f6ba282
- routing_test.go: 65e2d0af285a0d595597f6aa56057abc60386c81
- transaction.go: 5fee85f98e784f249a9797acb8a731d151c6f46b

## Limitations / next work

No feature has been removed from the approved scope. HTTP and HTTPS listener/certificate association, HTTPS upstream verification and mixed scheme behavior, advanced header/security/timeout controls, access lists, full redirect semantics, default/error branding, TCP/UDP streams, active health checks and automatic routing recovery remain incomplete. Only the round-robin algorithm and passive failover have live pool test evidence; weighted distribution, least-connections, IP affinity, WebSocket behavior, all redirect codes and IPv6 runtime behavior still need targeted qualification. Current default 404 and disabled access logging are fixture-stage behavior, not the approved public page or analytics implementation. Literal path and redirect URL restrictions are development-stage input validation, not a decision to narrow final supported behavior. Transaction verification is evidence of loaded worker revision, not proof that every route or backend is healthy. Linux procfs-based worker observation and directory permissions require qualification under the approved least-privilege container runtime; no additional host privileges are authorized. Real crash injection, filesystem power-loss durability, concurrent saves, startup orchestration and all native deployment platforms remain unqualified. Production database drivers and other dependencies are not selected here. No deviation approved or introduced; any proposed departure requires GOV-004 explicit prior approval.
