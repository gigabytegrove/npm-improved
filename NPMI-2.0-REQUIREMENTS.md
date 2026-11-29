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

Status: PENDING OWNER ANSWER.

- A — Clean-sheet application implementation; retain 1.x only for behavior, compatibility fixtures and importer research. Do not inherit its runtime or application architecture. Use reviewed reusable assets/specifications only if explicitly approved.
- B — Selective rebuild; retain audited, approved 1.x modules that pass requirements and replace the rest. Requires an explicit allowlist and module-level decision.
- C — Incrementally refactor the current 1.x architecture in the 2.0 branch, retaining its core implementation.

Recommendation (not approved): A. This does not decide programming language, proxy engine, framework, database, networking or any other open question.
Acceptance test: pending selected option and approved reuse boundaries.

No further architecture decisions have been approved in this register. Subsequent Q&A answers must be committed and verified on branch 2.0.
