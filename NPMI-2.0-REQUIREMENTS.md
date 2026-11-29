# NPMi 2.0 — Binding requirements and decision register

Status: OPEN — owner-led Q&A; no implementation authorized by this register alone.
Baseline reference: release/1.8.3-self-contained at a8746ea4d98a38ab7574ec8e63e58a5da2f0ba72.
Target branch: 2.0. Existing 1.x code is retained initially as a reference, not a mandate to inherit it.

## Governance

- Present one decision at a time, with options, tradeoffs, limitations and a clearly labeled recommendation. The owner may choose, combine or reject options.
- Record the exact accepted answer, requirement ID, scope, implementation constraints and observable acceptance tests. Distinguish approved requirements from proposals and unresolved decisions.
- Never treat silence, an assistant recommendation or an old implementation detail as approval. Resolve contradictions explicitly. No substitutions, feature removals, architecture changes or weakening of an accepted requirement without owner approval.
- Maintain traceability from requirement to implementation, tests, evidence and release status. No claims of testing or completion without evidence. Failed qualification means no production promotion.
- Complete the product/architecture Q&A and obtain owner approval of the consolidated requirements before starting the 2.0 implementation. This register is the authoritative 2.0 requirements file once approved; historical documentation is evidence, not overriding authority.
- Keep 1.x production branches, releases and live installations separate. No destructive migration, deployment or publication during planning.

### Owner approval authority — GOV-001 (APPROVED, mandatory)

Owner's explicit instruction, 2026-11-29:

> Well you will need to heavily document my answers as requirements, not just suggestions. Unless I explicitly approved, your recommendations are just advice, never approved.

The owner's explicit decisions are binding requirements, not suggestions. Every answer must be documented in this branch before proceeding to the next decision. Preserve the owner's exact wording verbatim, then translate it into individually numbered, testable MUST / MUST NOT requirements, including scope, exceptions, operational behavior, failure behavior, dependencies and acceptance criteria where applicable. Do not invent missing details: mark them OPEN and ask a follow-up. Where normalization changes or extends the meaning, seek explicit approval before treating the change as binding.

Each decision entry must include:
- Question ID, date, question and all relevant presented options.
- Owner's verbatim answer, including qualifications and exclusions.
- Status: OPEN, PROPOSED (assistant advice only), APPROVED (explicit owner authorization), REJECTED, or SUPERSEDED (linked to a new explicitly approved decision).
- Requirement IDs and normative wording traceable directly to the answer.
- Explicitly prohibited alternatives, unresolved details and affected previously approved requirements.
- Observable acceptance criteria, required test evidence, and implementation/verification status tracked separately from approval.
- For any later change: the prior decision, exact proposed change, reason and explicit owner authorization; never silently revise an approved requirement.

An explicit selection of a clearly stated option approves only that option and its stated scope, not adjacent recommendations. Silence, default selections, ambiguous replies, assistant advice, prior assistant-generated plans, historical code behavior, technical convenience, and passing tests are never approval. Do not proceed with an implementation choice that lacks authorization when it affects an approved requirement or product/architecture decision. The owner is the final decision authority. This approval rule takes precedence over any conflicting inherited documentation or planning assumptions.

## Existing explicit constraints (carried forward; implementation details still subject to Q&A)

| ID | Requirement |
| --- | --- |
| LOCK-001 | One NPMi application container; no mandatory firewall companion or persistent updater sidecar. Do not silently introduce extra services. Exact temporary update handoff and external database rules remain open. |
| LOCK-002 | No GitHub Actions across this project, including workflows, hosted or self-hosted Actions runners, CI checks, testing, compilation and release publication. Use owner-controlled build and qualification mechanisms. Existing inherited workflows must not execute. |
| LOCK-003 | Preserve NPMi name and approved November 29, 2026 visual identity: routing mark with three rightward arrows from one ring, NPMi wordmark, graphite #1F2937, blue #0D6EFD, white #FFFFFF, surface #F3F4F6, Inter. Obtain approval for full page designs; do not substitute another design. |
| LOCK-004 | Normal installations use prebuilt Docker images, not source compilation. A deployment must not be hardcoded to the owner's particular servers. Platform and networking compatibility must be explicitly defined. |
| LOCK-005 | Existing production configuration, database records, certificates, peer identities and roles must not be lost or silently reset. No automatic primary promotion or forced fresh installation as a repair. |
| LOCK-006 | Settings → Update remains an intended product capability. The exact secure container replacement architecture must be decided in Q&A, not assumed. |
| LOCK-007 | Do not create parallel migration installations or gratuitous directories/services as a routine repair. Necessary staging and rollback state must be bounded, documented and approved as part of the migration design. |
| LOCK-008 | Build complete working features, with straightforward administration, practical validation, actionable errors, accessible UI, and no needless operator barriers. |

## Required correction inventory — planning inputs, not yet approved implementation choices

- Separate firewall container regression: integrate the feature or explicitly select an alternative; define capability, namespace, ownership and host firewall boundaries. Never confuse an installed rule with actual enforcement. Resolve host networking versus bridge portability and stream publication.
- Update reliability: eliminate stale handoff mismatch, failed GHCR pulls, ambiguous progress, accidental data/role changes, and unverified rollback. Decide trust model for Docker access; a mounted Docker socket is effectively host-root access and must not be described as least privilege. A stopped container cannot finish its own replacement.
- NPMX: protect primary/secondary identity, existing peer IDs, reconnect codes and histories; separate initial pairing, reconnect, promotion and synchronization. Prevent silent promotion, duplicate peers, stale snapshot overwrites, and unsafe mixed-version replication.
- Performance: resolve analytics RAM growth, unbounded reporting, retention/indexing overhead, and control-plane interference with traffic. Set measurable memory, CPU, disk, throughput and latency budgets with realistic fixture sizes and reference hardware.
- Recovery and migration: preserve mounts and data, preflight compatibility, verify before cutover, provide bounded rollback, and avoid redundant migration systems. Test against real legacy fixtures and failure conditions.
- Deployment: stop tying installations to one OS or host path without approved constraints; document actual Linux-container platform support, ports, networking, required privileges and portable paths. Make fresh install distinct from existing-install upgrade.
- Release engineering: no inherited runtime overlay chain as an assumed design; decide clean build inputs, pinned dependencies, immutable artifacts, anonymous pull verification, offline verified fallback, local test execution, and publish only after real runtime qualification.
- UI: replace inherited/inconsistent presentation with the approved brand; verify desktop, mobile, navigation, complete forms, accessible focus and states. No premature modal dismissal or hidden core actions.
- Documentation: resolve stale companion/native updater/Actions instructions inherited from 1.x; docs must match the implemented deployment, actual tested capabilities and released version.

## Feature inventory to explicitly accept, revise or reject during Q&A

Source references: README.md, CHANGELOG.md, ROADMAP.md, DOCKER.md, deploy/compose.yaml and docs/src/guide/ on the baseline branch. These describe historical intentions and may contradict later releases; they are not blanket approvals for 2.0.

- Proxy hosts, redirections, 404/default sites, TCP/UDP streams, WebSockets, custom locations, advanced NGINX settings, access lists, HTTP/HTTPS and IPv6.
- Multiple upstreams, weighted round robin, least connections, IP affinity, primary/failover, upstream failure/timeout behavior.
- Certificate issuance/import, ACME HTTP/DNS challenges, provider selection, renewal, usage tracking, expiry and quarantine.
- Transactional configuration validation/reload, last-known-good routing, configuration history, health and recovery console.
- NPMX primary/secondary pairing, authenticated encrypted snapshots, stable peer identity, reconnect, controlled promotion, local render values, cluster-aware default site templates.
- SQLite, MySQL/MariaDB, PostgreSQL, database setup wizard, SQLite↔MySQL migration, shared MySQL, credentials and certificate coordination.
- Encrypted configuration/full disaster recovery backups, scheduling, retention, inspect/restore, rollback and portability.
- Instance networking/security modes (static, dynamic forwarded, dynamic DMZ, unmanaged), local firewall state and management CIDRs, stream policies, IPv4/IPv6, HTTP protection, rate and connection limits, IP/UA rules and audit.
- Analytics Center, per-host live traffic, trends, streams, request/connection history, IP and user-agent directories, errors/security, latency percentiles, filtering/export, retention, node scope, optional local GeoIP/ASN, evidence-based detection, scoped temporary blocks.
- Dynamic DNS A/AAAA, provider credentials, status, public IP detection and manual checks; historical providers Cloudflare, DuckDNS, No-IP, Dynu, Hurricane Electric, deSEC, DigitalOcean and Namecheap.
- Users, permissions, sessions, 2FA requirements, administrator elevation, audit, logs, health, recovery and mobile web management.
- Settings → Update: channels, release notes, check/update/restart/rollback/reinstall, progress, identity, verified artifacts, preservation, cluster sequencing and recovery.
- Android companion, notifications and integrations: scope and release timing explicitly TBD, not assumed mandatory.

## Q&A sequence

1. Foundation (rebuild strategy, backend, proxy engine, dependencies).
2. Deployment (Docker, networking, privileges, installer, storage).
3. Proxy functionality and load balancing.
4. Certificates.
5. Firewall and IPv6.
6. NPMX clustering and synchronization.
7. Database and storage.
8. Analytics and performance.
9. Administration, authentication and recovery.
10. Updates and distribution.
11. UI/UX and all page designs.
12. Compatibility and migration.
13. Additional functionality.
14. Security, qualification and release gates.

## Decision log

### Q-001 — Rebuild strategy

Date: 2026-11-29  
Status: APPROVED — explicit owner decision, option A.  
Implementation status: NOT STARTED.  
Verification status: NOT TESTED.

#### Question and options presented

How should NPMi 2.0 relate to the existing NPMi 1.x codebase?

- A — Complete ground-up rebuild: full architectural control and no inherited application technical debt; greatest development effort.
- B — Selective rebuild: retain individually approved, proven components; potential inherited limitations.
- C — Modernize existing codebase: faster development and easier backward compatibility; existing architectural constraints remain.
- D — Custom approach: entirely determined by the owner.

Technical insight presented: a ground-up rebuild does not mean abandoning NGINX, existing features, branding or compatibility with existing installations; it means independently implementing the application that manages them. This insight does not approve any separate technology or feature decision.

#### Owner's verbatim answer

> Q-001 — My decision: Complete ground-up rebuild
> Additional binding requirements: I'm assuming to get the most out of the system moving forward, a complete rebuild is probably the best course of action. It allows us to fully optimize the system, using all of our own code base, and not have to worry about working around something that was in the original NPMi.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-001 | NPMi 2.0 MUST be a complete, independently implemented ground-up rebuild of the NPMi application, not a refactor or selective rebuild of 1.x. | Source and architecture review demonstrates a new application implementation, with its own build and runtime entry points. |
| FND-002 | NPMi 2.0 MUST use its own first-party application codebase rather than inherit the original NPM/NPMi application runtime, backend, frontend implementation or internal architectural constraints. | Source provenance inventory and dependency/build graph demonstrate no inherited 1.x application code or runtime dependency in the shipped 2.0 application. |
| FND-003 | Architecture and implementation MUST be designed for 2.0 optimization without requiring workarounds for internal 1.x design decisions. Legacy compatibility MUST be handled at deliberately defined boundaries rather than by preserving the old application architecture. | Architecture review identifies legacy compatibility boundaries and demonstrates that core operation does not depend on the original runtime, schema or internal services. Exact compatibility requirements remain subject to Q&A. |
| FND-004 | Existing 1.x code MAY be consulted as a behavioral and compatibility reference; it MUST NOT become the implementation foundation of 2.0. | Review of reference material, new source, and build inputs; production artifact contains no inherited application runtime. |

#### Restrictions and implications

- Options B and C were not selected and MUST NOT be used as the development strategy.
- Do not carry over old application modules, runtime overlays, internal workarounds or unnecessary dependencies simply to shorten development.
- The branch's inherited files are currently reference material only. Retain access to the reference baseline; define the new implementation layout during subsequent planning.
- The owner's instruction to optimize is binding as a design objective. Numeric performance budgets, reference hardware and workload definitions are OPEN; no numerical target has been invented or approved.
- The answer does not prohibit standard third-party libraries, operating-system components, external protocol implementations or NGINX itself; the precise proxy engine and dependency policies are OPEN, not implicitly approved.
- Brand assets and historical product requirements are not inherited application code; their approved use is governed by the existing branding requirement and subsequent Q&A.
- Existing production deployments, data, certificates and cluster identities remain protected under LOCK-005. Migration behavior and supported legacy versions are OPEN for explicit decisions.

#### Required verification

Before any 2.0 release, produce a first-party source provenance and dependency inventory, independently build the new application without any 1.x runtime artifacts, inspect the resulting image and process tree, and review the architecture for dependencies on legacy internal components. Run performance tests against later approved workloads and targets. A source audit or successful build alone does not establish feature parity or performance qualification. No implementation or verification is claimed here.

### Q-002 — Primary application backend language

Status: OPEN — awaiting explicit owner answer. No option is preselected or approved.

Which language/runtime should implement the new NPMi management backend, API, configuration orchestration and application services?

- A — Go: compiled native executable, integrated concurrency and HTTP tooling; explicit resource and lifecycle management, with ecosystem choices for database drivers and other features.
- B — Rust: compiled native executable and memory safety without garbage collection; stricter ownership model and typically more implementation complexity.
- C — Node.js / TypeScript: mature web and asynchronous I/O ecosystem; requires a JavaScript runtime, with memory and concurrency behavior to qualify.
- D — Python: mature automation and integration ecosystem; interpreter and dependency packaging, with worker/concurrency design to qualify.
- E — Another language or explicitly specified combination.

Technical insight (advice only): Go is a strong candidate for a compact network-service control plane, but language alone does not establish performance, security or reliability. The choice does not determine the proxy engine, UI framework, database, updater architecture or dependency policy.

Acceptance criteria: pending the owner's decision and any stated exceptions.

Subsequent Q&A answers must be committed and verified on branch 2.0 before proceeding.
