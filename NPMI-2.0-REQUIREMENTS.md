# NPMi 2.0 — Binding requirements and decision register

Status: APPROVED — Q-067 owner authorization; engineering permitted. See final owner approvals and GOV-004 below.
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

### Practical scope and simplicity — GOV-002 (APPROVED, mandatory)

Owner's explicit instruction in Q-018, 2026-11-29:

> remember, we're not trying to overengineer the shit out of this project. SOME enterprise functionality. Not ALL enterprise.

NPMi MUST remain a practical reverse proxy management application with selected enterprise capabilities, rather than an attempt to implement every enterprise feature. Prefer the simplest complete, maintainable design that satisfies the approved requirements and makes ordinary administration straightforward. Do not propose or introduce additional services, abstraction layers, configuration workflows, duplicated controls, or advanced capabilities merely because they are technically possible. Any proposal to expand scope must identify the concrete operator benefit, complexity cost, and simpler alternative, with explicit owner approval required. Preserve all previously approved features and reliability, security, portability, accessibility, and data-protection obligations; simplicity is not authorization to remove existing or approved capabilities, skip qualification, or introduce unsafe shortcuts. Where an existing capability's status is unclear, resolve it explicitly rather than assuming it is required or excluded.

Acceptance evidence: requirement and architecture reviews demonstrate traceability of added complexity to approved functionality or necessary engineering safeguards; ordinary workflows require no unnecessary steps; unapproved enterprise expansions are absent; existing approved requirements and acceptance tests remain intact. No new numerical complexity threshold or blanket rejection of enterprise features is implied.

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

### Q-002 — Primary application backend language and independent administration

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A with additional binding requirements.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

Which programming language should power NPMi 2.0's backend, management API, configuration generation and internal application services?

- A — Go: compiled native executable, concurrency and HTTP tooling.
- B — Rust: compiled native executable, ownership-based memory safety.
- C — Node.js / TypeScript: JavaScript runtime and asynchronous I/O ecosystem.
- D — Python: interpreter and automation ecosystem.
- E — Another language or explicitly specified combination.

Advice presented (not a separate approval): Go is well suited to network infrastructure management. Rust offers low-level resource control with additional implementation complexity. Language choice alone does not establish performance or reliability. This question does not select the proxy engine or frontend.

#### Owner's verbatim answer

> Q-002 — My decision: Go
> Additional binding requirements: Go was always the best option with npmi. But I want to stress. Similar to how we're doing things now, the Admin UI must be it's own thing. I can't run on apache, or nginx. It needs to be independent so if there is an nginx crash, the admin ui is still accessible.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-005 | Go MUST be the primary implementation language for the new NPMi management backend, management API, configuration generation/orchestration and internal application services. | Source review, Go build manifest, compiled runtime inspection and management API integration tests demonstrate a first-party Go backend. |
| FND-006 | The Admin UI MUST be independently served and accessible without Apache or NGINX. Neither Apache nor NGINX may be required to serve its HTML, JavaScript, CSS, API requests, authentication or other resources essential to normal administrative access. | Directly access the configured management endpoint from an authorized client with the traffic engine stopped; login, navigation, static assets and management API remain functional. Inspect listener and request paths for independence. |
| FND-007 | Failure of NGINX (or the selected managed traffic engine) MUST NOT terminate, restart, disable, or make the independent administration service inaccessible merely because that engine failed. The admin service lifecycle and management listener MUST be independent of traffic-engine health. | In an isolated runtime, induce unexpected traffic-engine process termination and a startup failure; verify the same management endpoint remains accessible throughout, with authenticated requests and administration session intact. Repeat for invalid proxy configuration and failed reload. |
| FND-008 | The administration UI MUST retain independent access during a traffic-engine outage so an administrator can inspect its state and perform available administration operations without relying on the failed proxy. | During an induced failure, verify the UI accurately reports proxy failure, provides relevant diagnostic information and does not misrepresent unavailable proxy-dependent operations as successful. Specific recovery actions remain OPEN for the recovery Q&A. |

#### Scope, restrictions and failure behavior

- Go is approved for the management backend; Rust, Node.js/TypeScript and Python are not approved as replacement application backends. Frontend JavaScript or TypeScript, build-time tooling, ordinary Go dependencies, and auxiliary components are separate decisions and are not categorically prohibited or approved by this answer.
- Admin traffic must not be routed through the managed reverse-proxy service as its only access path. A direct authorized management access path must remain available. Apache must not be introduced as a required admin web server.
- Keep the single application container requirement LOCK-001: independence concerns service and failure boundaries, not authorization for a second container or external mandatory admin service.
- The separate administration endpoint must not become unavailable solely because a proxy-dependent health check fails or because process supervision handles a proxy crash. Container/process lifecycle design, health-check semantics, restart policy and service recovery mechanisms remain OPEN; they must satisfy FND-007.
- The UI may report unavailable traffic-dependent features truthfully; it must not display false success, indefinite loading or a misleading healthy status when the traffic engine has failed.
- This requirement addresses traffic-engine failure. It does not promise uninterrupted administration if the management process itself crashes, the entire container or host stops, storage/network access is lost, or the authorized management endpoint is unreachable. Those failure domains require their own decisions.
- Serving the UI directly from Go's HTTP server is a possible implementation consistent with the answer, not a separately approved framework, package, binary layout or supervision design.
- Exact management port, binding, HTTP/TLS policy, authentication, process model, recovery actions, Go version, dependency policy and resource targets remain OPEN. The mention of NGINX is preserved verbatim; proxy-engine selection is asked separately in Q-003 rather than inferred.

#### Required verification

On each supported release platform, demonstrate independent direct management access when the traffic engine is healthy, stopped, unexpectedly terminated, unable to start, and unable to reload an invalid configuration. Exercise authenticated page navigation, essential UI assets, management API and truthful failure reporting while the proxy is unavailable; verify no shared health/supervision policy restarts the whole application merely because the proxy failed. After restoring the traffic engine, verify both traffic and administrative access. Document the actual results and distinguish engine failure from total host/container failure. No implementation or test execution is claimed.

### Q-003 — Traffic / reverse proxy engine

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

What should NPMi 2.0 use to handle actual production network traffic, separately from its independent Go administration service?

- A — NGINX Open Source.
- B — Caddy.
- C — HAProxy.
- D — A first-party native Go reverse proxy engine.
- E — Another engine or explicitly defined combination.

Advice presented (not a separate approval): NGINX permits a completely new management implementation without reinventing the traffic engine; alternative engines have different protocol, module and maintenance considerations.

#### Owner's verbatim answer

> Q-003 — My decision: NGINX Open Source
> Additional binding requirements: It wouldn't make sense to move away from nginx. So we'll continue with that. Caddy sounds like a completely different project.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-009 | NPMi 2.0 MUST retain NGINX Open Source as its production reverse proxy and traffic engine, independently managed by the new first-party Go application. | Build manifest, image inspection, running process inspection and end-to-end proxy tests demonstrate that production proxy traffic is handled by NGINX Open Source. |
| FND-010 | NPMi 2.0 MUST NOT substitute Caddy, HAProxy, a newly written Go proxy engine, or another engine for NGINX Open Source without a subsequent explicitly approved change to this decision. Caddy-based development is outside the approved NPMi 2.0 scope. | Architecture and release-artifact review confirm no alternative production traffic engine has replaced NGINX. |
| FND-011 | NGINX MUST remain a distinct traffic-serving component; it MUST NOT become the required server or intermediary for the independent Go administration service, consistent with FND-006–008. | With NGINX stopped, crashed, or unable to load its configuration, authorized direct management access remains available and reports the actual engine condition. |

#### Scope, restrictions and operational implications

- The ground-up application rebuild remains mandatory under FND-001–004. Retaining the upstream NGINX traffic engine does not authorize reuse of the inherited NPM/NPMi application codebase, runtime overlays, or configuration-management architecture.
- NGINX Open Source is the approved edition. No mandatory commercial NGINX Plus dependency or alternate engine is authorized by this decision.
- The first-party Go application manages the selected engine and must keep its administrative service independent. Exact process ownership, supervision, configuration generation, validation, reload and recovery mechanisms remain OPEN; they must satisfy previously approved failure-isolation requirements.
- Exact NGINX version, package/build provenance, module list, optional extensions, TLS implementation details, listener configuration, networking model and feature-level compatibility remain OPEN for subsequent questions. No version or module is selected here.
- If a required feature cannot be satisfied by the approved engine or its approved extensions, document the limitation and seek an owner decision; do not silently change engines, drop the feature, or introduce another traffic-serving dependency.
- Caddy may be considered for a separate project only if independently authorized; no separate project is created or authorized by this answer.

#### Required verification

Inspect release manifests and actual runtime binaries to establish the NGINX Open Source edition and version. Exercise end-to-end traffic against every subsequently approved protocol and routing feature. Repeat independent administration fault-injection tests from Q-002 during NGINX failure. Verify the rebuilt Go management application has no inherited NPM/NPMi application runtime dependencies. Record results for each supported release platform. Specific protocol and module qualification matrices remain to be defined by later approved requirements. No implementation or testing is claimed.

### Q-004 — Admin UI implementation architecture

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option D with additional binding requirements.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

How should the independent Go administration service implement and deliver the browser UI?

- A — Go HTML templates: server-rendered pages with CSS and first-party JavaScript for interactive controls.
- B — Vanilla HTML, CSS and JavaScript: client-rendered application communicating with the Go API; no frontend application framework.
- C — Frontend framework: React, Vue, Svelte or another explicitly approved framework compiled into static assets served by Go.
- D — Hybrid architecture: Go-rendered pages with selectively enhanced client-side components.
- E — Another approach or combination.

Advice presented (not a separate approval): Go templates with selectively enhanced JavaScript components can support interactive administration without the overhead of a large frontend framework. All options can be delivered directly by Go without NGINX, Apache or an additional frontend container.

#### Owner's verbatim answer

> Q-004 — My decision: Hybrid architecture
> Additional binding requirements: Hybrid approach. Go HTML templates with a tailwind css.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-012 | The Admin UI MUST use a hybrid architecture: Go-rendered HTML pages with selectively enhanced client-side components for interactive workflows. | Architecture and source review demonstrate server-rendered page templates and client-side enhancement; runtime browser tests demonstrate both rendering and interactive functionality. |
| FND-013 | Go HTML templates MUST be used to render the administrative page structure. The UI MUST NOT be replaced wholesale by a client-rendered single-page application without explicit owner approval. | Inspect template source and actual HTTP responses for rendered administrative pages; inspect browser navigation and component boundaries. |
| FND-014 | Tailwind CSS MUST be used for the Admin UI styling implementation. Styling MUST follow the previously approved NPMi visual identity rather than substituting Tailwind defaults for that design. | Inspect Tailwind build/configuration and generated styles; compare implemented pages to the approved identity and subsequently approved page designs. |
| FND-015 | The hybrid UI and its essential resources MUST be delivered by the independent Go administration service and remain usable during NGINX failure, as already required by FND-006–008. The UI architecture MUST NOT introduce a required separate frontend container, Apache or NGINX dependency. | Deploy the single application container, verify direct administrative access and repeat the proxy-failure test matrix, including templates, CSS, essential client assets, login and API interactions. |

#### Scope, restrictions and operational implications

- Option D is approved with Go HTML templates and Tailwind CSS. A wholly client-rendered UI or replacement styling system is not authorized.
- The approved hybrid approach allows client-side interactivity but does not select vanilla JavaScript, a JavaScript library, a component framework, TypeScript, an asset bundler or any particular rendering/navigation protocol. The next decision addresses that boundary.
- Tailwind CSS version, build CLI, build-time runtime dependencies, packaging, source layout, design token implementation, and whether external browser asset requests are allowed remain OPEN. No CDN or Node.js runtime requirement is approved by choosing Tailwind CSS.
- The existing first-party application codebase, independent Go admin service, single-container constraint and approved branding remain binding. Using an approved styling dependency is not authorization to inherit the old application or UI.
- Exact page structure, navigation behavior, responsiveness, accessibility, interactive tables, forms, modals, dashboards and error states will be specified in subsequent UI/UX decisions. Do not infer their details from the technology selection.
- Specific client-side failure and recovery behavior remains OPEN; the prior independent admin service and truthful failure-reporting requirements continue to apply.

#### Required verification

Review the source and build output for Go templates and Tailwind CSS; inspect rendered HTML, verify styling against approved design assets, and exercise representative client-enhanced forms and dynamic components. Repeat administration access and asset delivery checks during a deliberately induced NGINX outage. Confirm the deployment does not require an additional frontend service. Later qualification must cover the approved page designs, supported browser widths, keyboard accessibility and interaction failure states. No code implementation or runtime testing is claimed.

### Q-005 — Client-side interactivity

Date: 2026-11-29
Status: APPROVED for the efficiency and long-term project-benefit objective; technology resolved by Q-005A below.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

Within the approved Go HTML template and Tailwind CSS hybrid UI, what client-side approach should implement interactive forms, modals, tables, live status updates and dashboards?

- A — First-party vanilla JavaScript using browser APIs and the Go API.
- B — Vanilla JavaScript with Alpine.js for declarative local component state and interactions.
- C — HTMX for server-rendered HTML fragment updates, with first-party JavaScript for other browser interactions.
- D — HTMX and Alpine.js together, with first-party JavaScript where necessary.
- E — Another approach or explicitly specified combination.

Advice presented (not approved): HTMX and Alpine.js can complement each other; vanilla JavaScript offers fewer dependencies and maximum control but requires more first-party interaction code.

#### Owner's verbatim answer

> Q-005 — My decision: Another approach or combination
> Additional binding requirements: Whatever is most efficient, and provides the most benefit to the project, and future development.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-016 | The client-side implementation MUST prioritize efficiency and long-term benefit to NPMi and its future development when selecting the interactive UI technology. | Document a comparative decision record covering runtime and development costs, maintainability, resource consumption, and compatibility with the previously approved architecture; demonstrate the selected approach meets the later approved qualification criteria. |
| FND-017 | The client-side implementation MUST remain consistent with the previously approved hybrid Go HTML templates and Tailwind CSS architecture, independent Go administrative service, single-container deployment and first-party application requirements. | Architecture and dependency review, interactive workflow tests, independent admin fault-injection tests and deployment inspection. |

#### Scope and unresolved details

- The owner explicitly approved the efficiency and future-development objective but did not name or explicitly approve a specific framework or library. Under GOV-001, this answer is not authorization for the assistant to select one unilaterally.
- Efficiency is an objective, not a claim that a particular library has already been benchmarked. The weighting of development time, maintenance burden, browser resource consumption, network overhead and server cost, and numerical performance limits are OPEN.
- No general-purpose JavaScript library, charting library, build tool, dependency version or live-update protocol is selected by this answer.
- Compare candidates using representative NPMi workflows, such as host editing, searchable/paginated tables, modals, live health and analytics updates, error handling and keyboard accessibility. These are proposed evaluation scenarios; precise workload, thresholds and implementation permission remain OPEN.
- Do not add dependencies solely for convenience, or rule them out solely to minimize dependency count, without documenting their actual project benefit and obtaining the required approval.

### Q-005A — Client-side technology confirmation

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — HTMX plus first-party vanilla JavaScript; additional libraries require explicit approval.
- B — HTMX plus Alpine.js plus first-party vanilla JavaScript.
- C — First-party vanilla JavaScript only.
- D — Defer technology selection until comparative evaluation.
- E — Another approach.

After the owner requested a clearer direction, the assistant recommended A, with Go for the backend, API and independent web server; Go HTML templates for rendered pages and reusable components; Tailwind CSS for styling; HTMX for dynamic content, asynchronous forms, filtering and pagination; and vanilla JavaScript for modals, interactive controls and live monitoring. The recommendation included locally bundled assets, no baseline Alpine.js, no required production Node.js runtime and no external frontend service. Rationale: keep browser-side execution lightweight, centralize application logic in Go, reduce duplicated rendering logic and preserve room for future development. These are architectural expectations, not measured performance results.

#### Owner's verbatim answer

> Q-005A — I explicitly approve Option A: HTMX + first-party vanilla JavaScript, including the proposed architecture and locally bundled frontend assets. Additional libraries require explicit approval.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FND-018 | The hybrid frontend MUST use HTMX and first-party vanilla JavaScript alongside the already approved Go HTML templates and Tailwind CSS. HTMX handles dynamic server-rendered updates, asynchronous forms, filtering and pagination; first-party JavaScript handles local interactive controls, modals and live monitoring. | Inspect source, dependency manifest and browser network activity; exercise each named interaction against the independently served Go UI. |
| FND-019 | Frontend assets MUST be bundled locally and served by the independent Go service. Required UI assets MUST NOT depend on CDN availability, external asset hosts, NGINX or Apache. | Block external network access, stop NGINX, and verify authenticated admin pages, styles, scripts, fonts and essential interactions still function with the Go service reachable. |
| FND-020 | Alpine.js and other additional frontend libraries MUST NOT be added without explicit owner approval. No dependency may be introduced merely because it simplifies implementation. Any proposed new library must be identified with its concrete benefit, cost, security/maintenance implications and alternatives for an owner decision. | Compare dependency inventory and shipped assets to approved decisions; each added library has an explicit approval record. Unapproved dependencies block qualification. |
| FND-021 | Production administration MUST NOT require a Node.js runtime or separate frontend service. All essential application rendering and frontend asset delivery MUST remain within the approved independent Go administration architecture. | Inspect final runtime image and process tree and test the complete admin service with no external frontend service or production Node.js runtime. |
| FND-022 | Technology selections MUST continue to satisfy the efficiency and future maintainability objective FND-016; approval of HTMX does not waive resource, accessibility or reliability qualification. | Run representative workflow, browser interaction, resource and failure tests against subsequently approved acceptance thresholds. |

#### Scope, restrictions and unresolved details

- This decision resolves the client-interaction technology left OPEN by Q-005. Do not substitute Alpine.js, React, Vue, Svelte or a different application framework without approval.
- Local packaging applies to essential frontend assets; it does not forbid legitimate outbound application integrations such as certificate issuance or DNS providers, which are separate decisions.
- The selected technology does not approve exact HTMX/Tailwind versions, build tools, specialized charting libraries, live-update transport, asset embedding mechanism or arbitrary third-party Go libraries. Broader dependency policy and exact version selection remain subject to subsequent planning.
- The approved architecture does not imply that HTMX replaces the authenticated API, client-side form validation, server authorization or secure request handling. API structure, authentication, CSRF protections and failure behavior are to be specified in the appropriate Q&A sections.
- Maintain FND-006–008, FND-012–017 and existing visual identity. No performance result or working implementation is claimed.

#### Required verification

Build and inspect locally bundled assets; verify no unapproved frontend library is shipped or loaded. Test host editing, asynchronous validation and save failure, filtering, pagination, modal keyboard behavior and live monitoring, including network interruption and NGINX failure. Demonstrate direct management access without external frontend assets or a production Node.js service. Exact browser support, resource limits and detailed functional acceptance criteria remain subject to further decisions.

### Q-006 — Docker networking model

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option C.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

How should NPMi interact with its host's network?

- A — Host networking only.
- B — Bridge networking only.
- C — Support both, host networking default on supported native Linux hosts.
- D — Support both, bridge networking default.
- E — Another networking approach.

Advice presented: support both using the same application image and implementation, with host networking as the default for supported native Linux installations and bridge networking as an alternative for explicit port mappings and network isolation. Host networking provides direct listeners without Docker port publication; bridge networking normally requires explicit host port publishing, including changes when new stream ports are exposed. Each mode needs independent qualification of firewall enforcement, original client IP visibility, streams and IPv6. Docker Desktop is not equivalent to native Linux host networking. This advice does not approve unrelated privileges or platforms.

#### Owner's verbatim answer

> Q-006 — My decision: Support both, host networking default

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-001 | NPMi 2.0 MUST officially support Docker host networking and Docker bridge networking. | Independent fresh-install and runtime qualification on each approved mode and platform; both modes documented and available to operators. |
| DEP-002 | Host networking MUST be the default deployment mode on supported native Linux Docker hosts. Bridge networking MUST be an explicitly selectable supported alternative, not an unofficial workaround. | Inspect default installation configuration and exercise fresh installations using the default and explicit bridge selection. |
| DEP-003 | Both network modes MUST satisfy the approved single-container application architecture and use the same NPMi application implementation and released image for a given platform. A separate mandatory firewall or frontend container is prohibited under LOCK-001. | Compare image digests on equivalent platform deployments, inspect running container inventory, and exercise the same management and routing functionality in each mode. |
| DEP-004 | NPMi MUST distinguish the actual network mode and accurately report mode-specific capabilities and limitations. It MUST NOT claim an unpublished bridge port is externally reachable, mistake a container address for a physical host address, or report firewall enforcement or original source IP visibility that has not been established. | Runtime tests of mode detection, published/unpublished ports, client IP visibility, firewall capability reporting, and unsupported/degraded cases. Exact UI representation remains OPEN. |
| DEP-005 | Both network modes MUST undergo independent qualification against approved routing, stream, management access, IPv4/IPv6, firewall, update and data-preservation requirements as those requirements are established. | Published mode-specific test matrix and actual runtime evidence; unsupported behavior or conflicting requirements require explicit owner resolution before release. |

#### Scope, restrictions and operational implications

- Native Linux host networking shares the host network namespace. Port conflicts are host-wide and must not be treated like bridge port mappings. Bridge mode uses explicit Docker publication for externally accessible listeners unless a separately approved routing topology provides access.
- The networking decision does not authorize privileged containers, NET_ADMIN, Docker socket access, host firewall modification, arbitrary host-wide rules, changes to Docker-managed chains, or access to unrelated containers. Permissions and firewall boundaries are separate decisions.
- A bridge-mode stream may require deployment-level port publication and container replacement. Whether this is managed automatically, and the mechanism and interruption policy, remain OPEN.
- Source IP preservation, IPv6 capability and protection must be verified for actual network topology; do not promise that Docker Desktop host networking provides direct host interface access or native Linux packet-filtering semantics.
- Default ports, configurable bindings, management exposure restrictions, named/custom networks, migration between modes, supported platforms, minimum Docker/kernel versions, and handling of unsupported host networking remain OPEN.
- Preserve existing installation data, certificates, peer identity and role under LOCK-005. This answer does not authorize changing network mode on any running installation or silently modifying existing deployments.
- Options A, B and D are not the approved deployment strategy. Additional network drivers are not approved by this decision.

#### Required verification

On approved platforms, deploy identical release images in isolated host-network and bridge-network fixtures; verify default/explicit mode selection, direct independent management availability, HTTP/HTTPS and each approved stream protocol, listener collisions and port exposure, persistence across restart/update, and accurate mode-specific diagnostic status. Test firewall boundaries and IPv6 when their requirements are approved, including assurance that unrelated host services and Docker networks are not modified. Document expected platform limitations separately from defects and obtain approval for any feature exceptions. No installation, implementation or runtime testing is claimed here.

### Q-007 — Supported Docker platforms and CPU architectures

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option C, with a broad Docker compatibility objective. Exact scope beyond option C and the meaning of full feature parity across constrained environments require confirmation in Q-007A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Native Linux AMD64 and ARM64 only.
- B — AMD64, ARM64, Docker Desktop and compatible NAS platforms.
- C — Everything in B, plus 32-bit ARM (ARMv7).
- D — Native Linux AMD64 only.
- E — Custom platform requirements.

Advice presented (not independently binding): option B would provide broad portability while limiting the release qualification burden. Docker Desktop host networking differs from native Linux, including access to physical interfaces and firewall capabilities.

#### Owner's verbatim answer

> Q-007 — My decision: Everything in B, plus 32-bit ARM
> Additional binding requirements: I want full support for anything that can run docker. So C makes the most sense.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-006 | NPMi MUST officially support native Linux Docker Engine on AMD64, ARM64 and 32-bit ARMv7. Published release images MUST cover linux/amd64, linux/arm64 and linux/arm/v7. | Inspect published multiarchitecture manifest and independently pull, deploy and qualify native runtime artifacts for all three architectures. |
| DEP-007 | NPMi MUST support Docker Desktop in Linux-container mode on Windows and macOS and compatible NAS platforms, in addition to native Linux servers. No restriction to one Linux distribution, a particular physical server or a particular NAS vendor is authorized. | Install and exercise the published image on documented representative environments, using the applicable approved network mode and the complete approved feature test matrix. |
| DEP-008 | Docker portability and broad environment support MUST be explicit design and release objectives. The owner's requirement is full support for anything that can run Docker; do not silently narrow it to the three currently enumerated architectures or dismiss a platform simply because it is uncommon. | Maintain a platform inventory, compatibility matrix, dependency/build feasibility assessment and actual runtime qualification results; document gaps and obtain explicit owner decisions before excluding any Docker-capable environment. |
| DEP-009 | Support MUST be genuine rather than a build-only or emulation-only claim. Each advertised architecture/environment MUST have runtime qualification covering the approved application, independent administration, routing, networking, storage, update and recovery requirements. | Native target execution evidence, functional results and release artifact checks; clearly identify any supplemental emulation tests and any unverified combinations. |
| DEP-010 | Platform-specific limitations MUST NOT be silently converted into feature removals, advertised as full parity, or hidden behind an inaccurate healthy status. Any conflict between the full-support objective and platform capabilities MUST be brought to the owner for an explicit resolution. | Capability detection tests, platform matrix review and traceability of any expressly approved exceptions. |

#### Scope, restrictions and operational implications

- Option C is binding. ARMv7/32-bit ARM is not optional or deferred merely because the recommendation favored B. The build, release and runtime qualification plans must accommodate 32-bit address space, dependencies, database drivers and resource behavior.
- Docker Engine's official installation matrix also lists ppc64le and s390x on certain Linux distributions. Docker build tooling recognizes additional architectures, but that is not proof of maintained Docker Engine support or application runtime compatibility.
- Windows-native container mode is different from Docker Desktop Linux-container mode. The owner has not explicitly approved a separate Windows-native NGINX/Go application runtime, so that question cannot be inferred from the selection of C.
- Docker Desktop host networking is Layer 4 and has platform-specific restrictions. Docker compatibility alone does not establish the availability of Linux host interfaces, firewall capabilities, privileged operations, or storage and networking semantics.
- Docker documents that Docker Engine v28 is the last major version supporting the Raspberry Pi OS 32-bit distribution specifically; this is not a blanket statement that all ARMv7 Linux Docker support has ended. Verify actual target OS and runtime versions and seek owner approval for any unavoidable compatibility or lifecycle boundary.
- The approved host-default/bridge-alternative requirements DEP-001–005 continue to apply. Exact minimum Docker/kernel versions, rootless support, specific hardware environments, other CPU architectures, full feature parity and any unavoidable capability exceptions remain OPEN; none may be resolved by silently narrowing the owner's request.
- Retain a single first-party NPMi application implementation across approved platforms; architecture-specific compilation and base/runtime packages are permitted as necessary for compatible images, subject to dependency and security requirements.
- No platform support has been implemented or qualified as part of this documentation change.

#### Required verification

Build and publish architecture-specific images with a verified manifest only after qualification. Use native target execution to establish functional compatibility, including 32-bit ARM resource and storage behavior, persistent configuration, certificate handling, independent administration during NGINX failure, approved stream protocols, networking, upgrades and rollback. Record exact hardware, OS, Docker version, networking mode and image identity. Maintain a clear distinction between build success, emulation, actual runtime qualification and verified platform support.

Official technical references checked 2026-11-29:
- https://docs.docker.com/engine/install/
- https://docs.docker.com/engine/install/raspberry-pi-os/
- https://docs.docker.com/engine/network/drivers/host/
- https://docs.docker.com/faqs/platform/

### Q-007A — Scope of universal Docker support and platform capability differences

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A with additional binding requirements.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — All five architectures, maximum practical compatibility; full core functionality; platform-specific exceptions require explicit approval.
- B — Three architectures initially, expand later with owner-approved release sequencing.
- C — Universal compatibility without feature exceptions; unresolved technical limitations block release.
- D — Custom compatibility requirements.

Advice presented: a single application codebase and multiarchitecture image distribution covering AMD64, ARM64, ARMv7, PPC64LE and S390X offers broad practical Docker portability. Host-level capabilities that differ between environments require explicit owner-approved alternatives or exceptions, rather than a claim of identical functionality.

#### Owner's verbatim answer

> Q-007A — My decision: All five architectures, maximum practical compatibility
> Additional binding requirements: I'd rather option for universal compatibility than targeted per OS/arch. Here and there fixes are fine, but the bulk majority of the code should be able to run regardless of the arch.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-011 | Official NPMi 2.0 release coverage MUST include linux/amd64, linux/arm64, linux/arm/v7, linux/ppc64le and linux/s390x, as applicable to supported Linux OS and Docker versions, in addition to the approved Docker Desktop Linux-container and compatible NAS environments. | Inspect public multiarchitecture manifest and architecture-specific artifacts; independently qualify native runtime execution on all five architectures. No three-architecture-only initial release is authorized. |
| DEP-012 | The application MUST be designed for universal portability with the vast majority of its first-party source shared across supported architectures and operating environments. NPMi MUST NOT be implemented as separate architecture- or OS-specific application products or divergent feature forks. | Source tree, build matrix, dependency inventory and code review demonstrate one shared application architecture and implementation, with platform differences isolated and justified. |
| DEP-013 | Targeted platform-specific fixes MAY be introduced where technically necessary for compatibility; they MUST be limited to the affected platform boundary and MUST NOT unnecessarily fork the core application, business logic, UI, database model, or configuration management. | Review each platform-specific source file, build constraint, conditional or package selection; document necessity, affected targets and tests proving common behavior elsewhere. |
| DEP-014 | All approved environments MUST provide the full core NPMi application functionality. Where a platform cannot provide an approved host-level capability, an alternative or exception requires explicit owner approval before it is treated as acceptable; do not silently disable or omit a feature. | Feature-by-platform and network-mode qualification matrix identifies actual supported behavior, missing capabilities and linked owner decisions for exceptions. |
| DEP-015 | Prefer portable dependencies, data formats and interfaces across all five architectures. Architecture-specific compilation, runtime package selection and narrowly scoped adapters are allowed where needed, but MUST NOT undermine universal application behavior or the approved dependency governance. | Cross-platform source and dependency audit, native runtime tests, portable data interchange tests, and documented treatment of word size, byte order, alignment and platform capabilities. |

#### Scope, restrictions and operational implications

- This decision expands DEP-006 to include PPC64LE and S390X; DEP-007–010 and DEP-001–005 remain binding. The previous three-architecture list is a subset, not an alternative release target.
- Universal compatibility is the owner's objective; do not hardcode assumptions about x86, a particular host distribution, machine-specific paths, integer width, or little-endian operation. S390X requires particular care with byte order; ARMv7 requires care with 32-bit limits. These are engineering implications, not newly approved libraries or implementation techniques.
- The same first-party application source and product features should run on the five approved architectures. Native binaries and container image digests will differ by architecture; this is not a violation of shared-source requirements.
- The owner has allowed occasional compatibility fixes, not blanket permission to add third-party libraries, exclude platforms, or relax approved functionality. Exact percentage of shared code is not specified; do not invent a numeric threshold. Report and justify the size and purpose of platform-specific code.
- Docker Desktop and NAS support remains subject to actual capability detection and qualification. No exception to core functionality or firewall/networking requirements is preapproved.
- Additional CPU architectures beyond the five, Windows-native containers, minimum host/runtime versions and specific hardware/OS support boundaries remain OPEN.
- Native POWER and IBM Z qualification infrastructure has not yet been established. Emulation or cross-compilation may supplement but cannot substitute for required native qualification under DEP-009. Lack of access is a release qualification blocker, not approval to omit the targets.
- No application code, images, host configuration or runtime tests have been changed or executed by recording this decision.

#### Required verification

Build the same source revision for each architecture; inspect artifact provenance and manifest platform descriptors; run the approved core feature suite on native hardware or native-architecture virtual machines for each target. Exercise representative Desktop and NAS deployments and approved host/bridge modes as applicable. Test cross-architecture data and configuration portability using the later approved import, backup and NPMX contracts. Review architecture-specific code and ensure no unapproved feature differences. Publish the compatibility matrix, test evidence and any owner-approved exceptions before production qualification.

### Q-008 — Installation and deployment experience

Date: 2026-11-29
Status: APPROVED for Docker Compose and an optional standard/guided installer; installer modes and standalone docker run scope resolved by Q-008A below.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Standard Docker deployment only: Docker Compose and docker run.
- B — Optional guided installer plus standard Docker deployment.
- C — Mandatory NPMi installer.
- D — Custom installation requirements.

Advice presented: provide official Compose definitions, a direct docker run command and an optional guided installer for prerequisite checks, network selection, storage configuration and initial deployment. All use the same prebuilt image. No particular Linux distribution, fixed host directory, source compilation or additional permanent application containers. Third-party container manager compatibility requires actual testing.

#### Owner's verbatim answers, in chronological order

> Q-008 — My decision: Optional guided installer + standard Docker deployment

Owner's subsequent clarification, before the decision was committed:

> needs to be compose and standard/guided installer

The clarification governs the final interpretation. Docker Compose and the standard/guided installer are expressly required. Standalone docker run was part of the original option but was not named in the clarification; do not assume it has been either retained or prohibited. Q-008A will resolve that distinction and the intended installer modes.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-016 | NPMi MUST provide official, complete Docker Compose deployment definitions and an optional standard/guided installer. Neither deliverable may be omitted or replaced by another deployment format without explicit owner approval. | Publish complete deployment artifacts and independently execute both direct Compose deployment and the installer. |
| DEP-017 | The installer MUST remain optional; direct Docker Compose installation and ordinary operation MUST work without it. The installer MUST NOT become a mandatory runtime service or exclusive deployment owner. | Install and operate through Compose without installer processes or artifacts; inspect runtime inventory. The update mechanism remains a separate decision. |
| DEP-018 | The installer MUST support prerequisite checks, network-mode selection, persistent storage configuration and initial deployment as described in option B. It MUST distinguish fresh deployments from existing installations and MUST NOT silently overwrite or reinitialize existing persistent state. | Exercise valid installation, prerequisite failures, port/storage conflicts, existing-install detection and preservation of data. Specific migration workflows and standard/guided mode semantics remain OPEN. |
| DEP-019 | All approved installation paths MUST deploy the same official prebuilt NPMi image for the selected release and platform, without normal-install source compilation or mandatory additional application containers. | Compare release identity across equivalent deployments; execute installation from published images without build tooling and inspect the container inventory. |
| DEP-020 | Installation MUST remain portable across approved Docker platforms and MUST NOT require a particular Linux distribution, hardcoded physical host, fixed host directory or specific container-management UI. | Qualify configurable locations, supported network modes and representative environments; document tested compatibility rather than claiming unverified support. |
| DEP-021 | Installation MUST satisfy the previously approved host-default/bridge-alternative networking, single-container architecture, five-architecture distribution, and data-preservation requirements. | Cross-reference DEP-001–015 and LOCK-001/004/005; verify equivalent core operation and explicitly approved platform exceptions. |

#### Scope, restrictions and operational implications

- The owner's final clarification explicitly requires Compose and a standard/guided installer. Whether standard and guided refer to two modes within one installer is OPEN and will be confirmed rather than guessed.
- No custom installer language, command-line syntax, prompt sequence, unattended flags, deployment path, root/service-manager dependency or Docker API privilege is approved by this decision.
- Standalone docker run support remains OPEN following the clarification. Do not treat a standalone command as a required third deliverable or prohibit its use until the owner resolves it.
- Portainer, Dockge, Dokploy and NAS container managers may consume standard Compose definitions where compatible; specific supported products and versions require evidence.
- Normal installations use prebuilt releases. Existing installation migration, backup, update, rollback and security privileges are separate decisions.
- No application code, installer, image, or deployment has been created or tested by recording this decision.

#### Required verification

Execute direct Compose and installer deployments with official images, each supported network mode and applicable platform prerequisites. Verify fresh-install safety, cancellation/error reporting, persistence, no mandatory installer service, and equivalent core operation. Specific test cases for standard and guided behavior will be derived from Q-008A. Record actual runtime evidence rather than treating this documentation as implementation.

### Q-008A — Standard/guided installer behavior and standalone deployment

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Direct Docker Compose deployment plus one optional installer with Standard and Guided modes, without a separately maintained standalone docker run installation method.
- B — Everything in A, plus officially documented and independently qualified standalone docker run support.
- C — Different installer behavior, specified by the owner.

Advice presented: maintain a single Compose-based deployment contract to reduce installation, troubleshooting, migration and update complexity. Direct Compose users download and configure the official definition. Standard installation uses documented defaults, minimal interaction, prerequisite checks and deployment. Guided installation permits interactive customization of networking, ports, storage, database configuration and other approved deployment settings. Both installer modes deploy the same official image through Compose.

#### Owner's verbatim answer

> Q-008A — My decision: Compose + Standard/Guided installer

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-022 | Docker Compose MUST be the common official deployment contract for direct installation, Standard installation and Guided installation. The installer MUST generate or use the same Compose-based deployment rather than introducing a parallel deployment architecture. | Compare resolved Compose configuration and image identity for equivalent settings across the three installation experiences; inspect persistent resources and runtime service inventories. |
| DEP-023 | The optional installer MUST offer Standard mode, providing a quick installation with documented defaults, minimal operator interaction, automatic prerequisite checks and deployment. | Execute a fresh Standard installation; verify documented defaults, prerequisite reporting, successful deployment and independent management access. |
| DEP-024 | The same optional installer MUST offer Guided mode, allowing interactive customization of supported network mode, listener ports, persistent storage, database configuration and other approved deployment settings. | Exercise every approved guided option and verify generated configuration matches the operator's selections and passes runtime validation. |
| DEP-025 | Direct Docker Compose installation MUST remain independently documented and operational without first running the installer. Standalone docker run MUST NOT be maintained as a separate official installation contract unless the owner subsequently approves it. Ordinary Docker administration commands are not prohibited. | Deploy using only official Compose artifacts and documented prerequisites; inspect documentation and release qualification matrix for the approved installation scope. |
| DEP-026 | Standard, Guided and direct Compose deployments MUST preserve the same approved application features, single-container design, image distribution and platform compatibility requirements. The choice of installation experience MUST NOT create a different application edition or arbitrary feature restrictions. | Compare functional qualification results across installation paths, using the same image and equivalent settings; verify any platform-specific exception has owner approval. |

#### Scope and restrictions

- Q-008A resolves the standalone docker run and installer-mode uncertainties identified in Q-008. The two officially supported deployment mechanisms are direct Compose and one optional installer with two operating modes.
- Standard mode is not authorization to invent default ports, storage paths, credentials, database settings or privileges. Previously approved defaults apply; remaining defaults are OPEN.
- Guided mode may expose only supported, approved configuration choices. It must not silently provision an unapproved database service, change host security policy, or require a platform-specific deployment architecture.
- Exact installer language, command syntax, unattended configuration support, distribution mechanism, persistent path layout, database defaults, upgrade behavior and privilege model remain OPEN.
- DEP-016–021 and all prior networking, platform, data preservation and single-container requirements remain binding.
- No code, installer artifacts or deployment changes have been made; no runtime verification is claimed.

#### Required verification

Qualify all three installation experiences with published images, each approved network mode and applicable supported platforms. Exercise missing prerequisites, invalid input, port collisions, inaccessible storage, existing-install detection and cancellation/failure behavior. Verify no existing data is silently overwritten, and no permanent installer or extra application container is introduced. Compare effective configuration and functional behavior for equivalent deployments. Record real installation and runtime evidence.

### Q-009 — Persistent storage and deployment layout

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option C.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Single unified bind-mounted data directory.
- B — Separate application data and certificate mounts.
- C — Unified storage with bind mount and named volume support; configurable bind mount is the default.
- D — Custom storage architecture.

Advice presented: one unified persistent data root simplifies storage discovery, portability, recovery and migration. A configurable bind-mounted directory provides direct host access; Docker-managed named volumes provide an alternative for environments where host paths are inconvenient. Consistent database backups still require appropriate snapshot or export procedures, not indiscriminate copying of live database files. Example directory layouts were illustrative only.

#### Owner's verbatim answer

> Q-009 — My decision: Unified storage with bind mount and named volume support

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-027 | NPMi MUST use one unified logical persistent application data root, mounted at a stable internal container path, with documented organization for application state, certificates, configuration, backups, logs, analytics, security and cluster state as applicable to approved features. No additional mandatory persistent application-data mount may be introduced without explicit owner approval. | Inspect deployment definitions, runtime mounts and data inventory; recreate the container and verify every required category of durable state survives. |
| DEP-028 | NPMi MUST officially support both a configurable host bind mount and a Docker-managed named volume as alternative ways to mount the same unified data root. The internal storage layout and core application behavior MUST remain equivalent. | Deploy with both storage methods; compare effective internal layouts and exercise equivalent core features and persistence. |
| DEP-029 | A configurable host bind-mounted directory MUST be the default storage method. A named volume MUST be an explicitly selectable supported alternative, including in the approved Compose and installer experiences. No fixed physical host path is authorized. | Verify Standard defaults, Guided selection and direct Compose definitions for both storage modes. |
| DEP-030 | Backup, restore, migration, container recreation, update and rollback MUST preserve the unified persistent state in both approved storage modes; named-volume users MUST NOT be required to switch to a bind mount to perform ordinary supported lifecycle operations. | Exercise consistent backup/restore, recreation and approved update/rollback and migration workflows for both modes; compare data and identity before and after. |
| DEP-031 | Unified storage MUST NOT weaken secret protection or data preservation. The application MUST detect inaccessible or incompatible storage and MUST NOT silently substitute an empty data root, reset configuration or expose private keys and credentials through file-serving or backup interfaces. | Test missing/unwritable mounts, ownership failures, container restart/recreation and unauthorized access to sensitive data. Verify errors do not destroy or replace prior state. |

#### Scope, restrictions and operational implications

- Separate required application-data and certificate mounts are not the approved 2.0 storage architecture. Existing 1.x separate mounts remain legacy migration inputs and must be preserved under LOCK-005 until an approved migration succeeds.
- A single logical data root does not mean a single database file or a flat, unstructured directory. Organize state by purpose; the example subdirectory names in the question are not approved fixed paths.
- The unified root covers persistent local application state; it does not preselect a database engine or disallow a separately approved external database or backup destination.
- Additional non-data mounts for approved host integration, device access or runtime privileges are separate decisions. This choice does not authorize Docker socket access or unrestricted host filesystem access.
- Exact internal mount path, default host path, volume name, directory names, ownership/UID/GID model, filesystem prerequisites, temporary staging, external database placement, backup consistency mechanism and retention are OPEN.
- No named-volume support or bind-mount implementation has been built or tested. No existing storage has been moved or altered.

#### Required verification

Use the same release image and equivalent settings for a bind-mounted deployment and a named-volume deployment. Verify initialization, restart, removal and recreation of the application container without removing storage, persistence of all approved durable state, ownership/access errors, recovery and the approved lifecycle operations. Exercise backup/restore and legacy import without assuming a host-visible named-volume path or copying an inconsistent live database. Record actual runtime evidence, including cross-platform filesystem limitations and any explicitly approved exceptions.

### Q-010 — Listener ports and address binding

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Fixed internal listener ports: HTTP 80, HTTPS 443, Admin 81, with bridge host-port remapping.
- B — Fully configurable ports and IP address binding: retain default HTTP 80, HTTPS 443, Admin 81; allow independent configuration of all three listeners and selectable local IP addresses.
- C — Fixed traffic listener ports, configurable independent Admin listener.
- D — Custom listener requirements.

Advice presented: option B accommodates dedicated public IP addresses, hosts with multiple network interfaces, parallel test deployments, and shared Docker hosts using the same image. Host networking allows direct binding to available addresses; in bridge mode the external host address and port are Docker publication settings, separate from the container's own listener address and port. The example interface was illustrative, not an approved page design. Management exposure, TLS, firewall enforcement and runtime port changes are separate decisions.

#### Owner's verbatim answer

> Q-010 — My decision: Fully configurable ports and IP address binding

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-032 | Default TCP listener ports MUST be HTTP 80, HTTPS 443 and the independent Go Admin service 81. | Fresh default deployment demonstrates the three actual listeners and their distinct service responsibilities in each approved network mode, subject to expressly approved platform exceptions. |
| DEP-033 | HTTP, HTTPS and Admin listener ports MUST each be independently configurable. Neither host networking nor bridge networking may force a fixed internal traffic listener port or require rebuilding the application image to change it. | Configure nondefault ports individually and in combination; verify successful HTTP, HTTPS and direct management connections with the same release image. |
| DEP-034 | NPMi MUST support selecting specific available IPv4 and IPv6 local listener addresses for the HTTP, HTTPS and Admin services, independently of one another, subject to the previously approved platform capability policy. | Exercise distinct local addresses, wildcard and specific-address configurations as applicable, dual-stack behavior, and address availability errors. Verify observed sockets and reachability rather than configuration text alone. |
| DEP-035 | In host mode, listener configuration MUST apply to addresses actually available in the host network namespace. In bridge mode, the application listener configuration MUST distinguish container-local bindings from Docker host publication addresses and ports. Both MUST be configurable through the approved deployment contract where supported. | Verify effective NGINX and Go listener addresses, Docker Compose resolved mappings and actual connections from authorized external test clients; reject or accurately report unavailable bindings and unpublished ports. |
| DEP-036 | Admin listener configuration MUST remain independent of NGINX and must not require routing management traffic through the proxy engine. A change to the Admin listener MUST NOT require changing the NGINX reverse proxy configuration solely to serve that management endpoint. | Change the Admin listener independently, verify traffic listener configuration remains intact, and demonstrate authorized direct management access on the configured address and port during NGINX failure. |
| DEP-037 | Listener changes MUST preserve existing proxy definitions, persistent data, certificates and cluster identities. Invalid, unavailable or conflicting address/port settings MUST be reported truthfully without silently choosing another port or destroying existing configuration. | Test occupied ports, absent local addresses, overlapping bindings, invalid input, failed reconfiguration and container recreation; compare durable state and validate accurate error messages. The exact change/rollback procedure remains OPEN. |

#### Scope, restrictions and operational implications

- This decision selects configurable listener ports and IP bindings, not unconditional public exposure of the management service. The default bind addresses, trusted sources, initial setup access and Admin HTTPS policy remain OPEN.
- Do not confuse a port being configured or a socket listening with public reachability or permitted firewall access. Host and bridge network modes retain their distinct semantics under DEP-001–005.
- Changing external Docker publication can require container recreation; the owner has not yet selected an in-app network reconfiguration or Docker access mechanism. Do not promise zero downtime or automatic host changes.
- HTTP/HTTPS traffic binding does not decide per-route IP selection, arbitrary stream port policies, ACME validation on nonstandard ports, or automatic firewall rule changes. These remain separate questions.
- The same application image must support all approved configurations. No new mandatory container, host-wide privilege, or platform-specific feature exclusion is authorized.
- No actual listener, Compose file, application code, firewall rule, or running deployment has been changed. No runtime test has been executed.

#### Required verification

Qualify default and independently customized listeners in host and bridge modes across applicable approved environments. Verify actual listening sockets, IPv4/IPv6 connections, distinct local IP assignments, bridge publication mapping, HTTP/HTTPS behavior, authorized management accessibility, conflicts, and persistent state after restart/recreation. Repeat the independent Go Admin fault-injection tests while NGINX is stopped or crashed. Document any platform capability difference and obtain explicit owner approval before accepting exceptions.

### Q-011 — Default administrative network access

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Localhost only by default; remote administration must be explicitly enabled.
- B — Configurable trusted networks by default: explicitly configured management source IPs/CIDRs, with loopback-only initial access when no trusted network has been configured.
- C — All available addresses by default; rely on authentication and external firewall protection, with optional source restrictions.
- D — Custom management access policy.

Advice presented: allow deliberately selected management networks during installation, with local access when none are configured. This permits public-facing websites and streams to operate normally while restricting administration. Management access restrictions must operate independently of NGINX, and operators need a reliable recovery path if locked out. Example addresses shown were illustrative, not actual defaults.

#### Owner's verbatim answer

> Q-011 — My decision: Configurable trusted networks by default

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-038 | NPMi MUST restrict the independent Admin service to explicitly configured trusted management source IP addresses and CIDR networks by default. Unapproved remote sources MUST be denied administrative access; valid authentication alone MUST NOT bypass the source policy. | Test permitted and denied sources with valid and invalid credentials, including direct requests to UI and API endpoints; verify that public proxy traffic remains unaffected. |
| DEP-039 | When no trusted remote management network is configured, initial administrative access MUST be loopback-only. The system MUST NOT automatically trust all private address ranges, all Docker networks, or all public addresses. | Fresh deployments without trusted networks reject remote access; verify the documented local bootstrap path in applicable host and bridge modes. |
| DEP-040 | The approved direct Compose and Standard/Guided installation experiences MUST provide a documented, usable path to configure trusted management sources and establish initial authorized access. Administrators MUST be able to deliberately change the trusted source policy. | Execute all installation experiences with and without configured trusted networks; establish authorized first access and test subsequent policy changes. |
| DEP-041 | The management source policy MUST support explicitly selected IPv4 and IPv6 source addresses/networks and MUST remain effective independently of NGINX availability. It MUST respect actual source address visibility in each approved network mode and MUST NOT trust arbitrary forwarded client-IP headers. | Test IPv4/IPv6 allowed and denied sources, forged forwarding headers, supported network modes and administration during a deliberately induced NGINX failure. |
| DEP-042 | NPMi MUST provide a reliable authorized recovery path for accidental administrative lockout. It MUST NOT automatically remove access restrictions or publicly expose administration merely because configuration is invalid or an authorized source becomes unreachable. | Exercise a deliberately induced lockout and the subsequently approved recovery procedure; verify access restoration without data loss or unauthorized remote access. |
| DEP-043 | Management restrictions MUST apply to all protected administrative entry points and MUST NOT unintentionally restrict ordinary proxied HTTP/HTTPS or approved stream traffic. Admin access state MUST be reported truthfully, distinguishing source restrictions, listener bindings, Docker port publication and packet-filtering enforcement. | Inspect all protected admin routes and actual listener behavior; test public traffic and independent management access with policy enabled. Verify status in unavailable or ambiguous source-visibility conditions. |

#### Scope, restrictions and operational implications

- Option B is approved. An unrestricted remotely reachable Admin service is not the default. Trusted networks do not replace application authentication or authorization.
- The example LAN and VPN CIDRs in the question are not default trusted ranges. No network may be guessed from a particular customer's environment or the owner's infrastructure.
- A configured trusted source is distinct from a listener bind address, a Docker published port and a host firewall rule. DEP-032–037 remain binding.
- The exact policy-enforcement layer (Go request checks, network filtering or combined controls), secure first-access method, local recovery interface, management HTTPS, reverse-proxy trust policy and handling of bridge NAT/source-address limitations remain OPEN. No Docker socket, NET_ADMIN, host firewall modification, new service or additional container is authorized by this decision.
- On bridge/Desktop platforms, loopback inside the container may not be reachable directly from the Docker host. The approved installation design must provide a genuinely usable local/bootstrap access path without silently trusting the Docker gateway or exposing administration to unapproved remote clients.
- An administrator may explicitly configure remote management sources, but public management exposure must not occur automatically. Whether to allow unrestricted source ranges as a deliberate override remains OPEN.
- No application implementation, running deployment, firewall rule or actual network access policy has been changed.

#### Required verification

Qualify initial access, trusted and untrusted IPv4/IPv6 sources, all protected administrative endpoints, policy updates, forged source headers, applicable host and bridge networking, proxy failure, accidental lockout and authorized recovery. Verify the approved installation paths can establish first access without relying on a publicly exposed setup listener or guessing trusted networks. Test public HTTP/HTTPS and approved streams concurrently to ensure the management policy does not block unrelated production traffic. Record exact observed source addresses and actual enforcement results; unresolved platform restrictions require explicit owner resolution.

### Q-012 — Independent Admin UI transport security (HTTP/HTTPS)

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — HTTP default, optional HTTPS.
- B — HTTPS default, optional HTTP: persistent locally generated self-signed bootstrap certificate, administrator-provided certificate/key and subsequently approved managed certificate support. Explicit opt-in to HTTP only, with a warning and no automatic downgrade.
- C — HTTPS only.
- D — Custom Admin transport requirements.

Advice presented: a trusted-source allowlist does not encrypt credentials and session traffic. TLS should be served directly by the independent Go Admin service. A self-signed bootstrap certificate encrypts traffic but does not automatically establish a browser-trusted identity; the administrator needs a documented verification or trust-establishment process. Administrators can subsequently configure a trusted certificate or explicitly enable HTTP for an arrangement where another trusted system handles encryption. The illustrative SSL settings UI was not an approved page design.

#### Owner's verbatim answer

> Q-012 — My decision: HTTPS default, optional HTTP

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-044 | The independent Go Admin service MUST use HTTPS by default, including first setup, on its configured management listener (default port 81). NGINX or Apache MUST NOT be required for Admin TLS termination or delivery. | Fresh installation reaches the Admin UI over HTTPS; inspect the actual Go TLS listener and repeat the test with NGINX stopped or crashed. |
| DEP-045 | When no administrator-provided or managed certificate is available, NPMi MUST generate a persistent local self-signed bootstrap certificate and private key. It MUST provide a documented way to verify or establish trust in that certificate rather than encourage blindly ignoring browser warnings. | Verify initial certificate/key generation, persistence across restart/recreation, correct configured identity and the documented trust/verification process. Exact identity and renewal mechanisms remain OPEN. |
| DEP-046 | Administrators MUST be able to install a custom certificate and corresponding private key for the independent Admin service. The service MUST support managed certificates according to the subsequently approved certificate management requirements. | Exercise valid certificate/key installation, mismatched or invalid input, replacement and restart/recreation; verify presented certificate identity and independence from NGINX. Managed issuance and renewal tests follow later decisions. |
| DEP-047 | HTTP MUST remain available as an explicitly configured optional management transport, with a clear warning that direct plaintext HTTP does not encrypt credentials or session traffic. HTTPS failure MUST NOT silently downgrade the Admin service to HTTP. | Verify explicit HTTP selection, clear warning, persistence of the chosen transport, and behavior under invalid, expired, or unavailable TLS material; verify no unintended plaintext listener or fallback appears. |
| DEP-048 | The approved management source restrictions, authentication and independent administration requirements MUST apply regardless of the chosen HTTP/HTTPS transport. Choosing HTTP or HTTPS MUST NOT bypass trusted-network restrictions or authorize public exposure. | Test trusted/untrusted IPv4/IPv6 clients, protected UI/API endpoints, actual network-mode exposure, and NGINX failure in each approved transport mode. |
| DEP-049 | Admin certificate private keys and persistent TLS settings MUST be protected and preserved under the approved unified storage and data-preservation contracts. Failure to load replacement TLS material MUST be reported truthfully and MUST NOT silently reset existing credentials, certificate state, or management security policy. | Inspect file access controls and backup behavior; inject invalid or inaccessible certificate material and verify failure reporting, preservation and the subsequently approved recovery procedure. |

#### Scope, restrictions and operational implications

- Option B is approved. HTTPS is the default; HTTP-only default and HTTPS-only mandatory policy are not the approved choices.
- The Admin HTTPS service uses the configured independent Admin port, which defaults to 81; selecting HTTPS does not change the approved public HTTPS traffic listener default of 443.
- The self-signed certificate is not equivalent to a publicly trusted certificate. An encrypted connection alone does not prove server identity unless the certificate is authenticated. Initial trust establishment, DNS/IP SAN selection, certificate lifetimes, renewal, TLS policy, and recovery remain separate engineering decisions.
- No particular certificate library, private CA, public CA, ACME implementation, external proxy trust arrangement or automated certificate issuance strategy is approved here.
- HTTP must be a deliberate operator decision and must not automatically expand trusted networks. Whether HTTP and HTTPS can operate concurrently, whether an HTTP-to-HTTPS redirect listener is provided, and how secure cookies and forwarded TLS information are handled remain OPEN.
- Existing independent Go administration, host/bridge networking, configurable ports, unified storage and trusted management requirements remain binding.
- No application code, certificate, runtime listener or deployment has been changed or tested by this documentation update.

#### Required verification

Qualify default HTTPS first access, actual certificate identity and trust verification, private key protection, certificate persistence, custom certificate replacement, explicit HTTP opt-in and warnings, and failure without plaintext downgrade. Exercise both network modes and applicable approved platforms; verify source policy and authentication remain effective, and demonstrate independent administrative access during NGINX failure. Managed issuance, certificate renewal and emergency recovery qualification must follow the later approved requirements. Record actual runtime evidence rather than treating document approval as implementation.

### Q-013 — Runtime privileges and host/Docker access

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Strictly restricted container: no Docker socket, privileged mode or blanket host access; specific capabilities only, with operator or separately approved external lifecycle mechanism.
- B — Selectively authorized privileges: restricted container by default, with explicitly enabled, narrowly scoped integration for approved lifecycle and host operations.
- C — Direct Docker daemon access explicitly authorized by the operator, acknowledging its potential root-equivalent host access.
- D — Fully privileged container.
- E — Custom permission architecture.

Advice presented: grant only the permissions needed for approved functions, preserving the single-container architecture and avoiding unnecessary access to the host. Low-port binding, network filtering and container lifecycle operations have different privilege requirements. A conventional rootful Docker socket can provide root-equivalent host control, and mounting it read-only does not restrict API operations to reads. Host networking plus NET_ADMIN can affect the host network namespace. In-app updates and integrated firewall management must not be silently sacrificed; their actual permission boundaries and execution mechanisms require separate decisions.

#### Owner's verbatim answer

> Q-013 — My decision: Selectively authorized privileges

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-050 | NPMi MUST operate with restricted runtime privileges by default and receive only the permissions necessary for approved functionality. Every granted capability, host mount, device mapping or elevated execution boundary MUST have a documented functional purpose and explicit owner approval of the applicable mechanism. | Audit the effective runtime capability sets, user identities, mount list, device access, Docker security configuration and operation-to-permission mapping; demonstrate approved functions using the documented permissions. |
| DEP-051 | Blanket privileged container mode and unrestricted access to the Docker daemon or host filesystem MUST NOT be default requirements. A raw Docker socket MUST NOT be represented as a narrowly scoped or read-only API merely because the socket file is mounted read-only. | Inspect actual Compose definitions, installer output and runtime settings; negative tests verify ordinary application processes cannot perform unapproved Docker or host operations through available integration paths. |
| DEP-052 | Privileged lifecycle, firewall and other host operations MUST be explicitly authorized and constrained to the approved task, using a separately approved execution boundary. Normal administration, ordinary proxied traffic and unrelated application components MUST NOT receive unrestricted host privileges merely because a specific feature requires elevation. | Review trust boundaries, identities, interfaces and operation allowlists; attempt unapproved operations, malformed requests and access by unauthorized users; demonstrate rejection and absence of unintended host effects. |
| DEP-053 | Host-network and bridge-network permissions MUST be evaluated against their actual namespace and platform capabilities. Network filtering MUST NOT silently modify unrelated host services, interfaces or Docker-managed policy outside the separately approved firewall scope. | Run isolated host/bridge tests with unrelated listeners, networks and existing firewall rules; compare host state before and after approved operations and injected failures. Detailed firewall policy and execution mechanism remain OPEN. |
| DEP-054 | Selective privilege restrictions MUST NOT be used to remove or silently weaken approved integrated firewall, in-app update, single-container, portability or recovery requirements. Conflicts or unavailable platform capabilities MUST be reported and resolved through explicit owner decisions rather than hidden fallback behavior. | Cross-reference approved functional requirements, permission availability tests, capability reporting, platform matrix and linked owner-approved resolutions. |
| DEP-055 | No mandatory permanent extra application container or mandatory firewall/updater sidecar may be introduced as a consequence of the privilege architecture. Any lifecycle handoff, host integration, temporary process or additional infrastructure requires its own explicit decision and must comply with the existing single-container and optional-installer requirements. | Inspect normal operation and lifecycle inventories, direct Compose and installer behavior; review the subsequently approved lifecycle design and test cleanup/recovery behavior. |

#### Scope, restrictions and operational implications

- This approves the selective privilege policy, not any particular Linux capability, user account, UID/GID, privileged executable, rootless mode, Docker socket mount, authorization plugin, socket proxy, host daemon, temporary update helper, service manager or firewall mechanism.
- Low-port binding, container networking, packet filtering and image replacement are separate privilege problems. Do not grant a broad capability set to solve a narrower problem without a documented proposal and explicit approval.
- An unrestricted rootful Docker API remains a significant trust boundary even if the socket file itself is read-only or the client process runs as a non-root user. Do not imply that filesystem permissions alone restrict Docker API actions.
- In native Linux host-network mode, NET_ADMIN can provide control over host-network state. Bridge-mode isolation and Desktop restrictions must be evaluated separately. No capability or permission to change host-wide rules is authorized by this decision alone.
- A running process cannot complete its own work after its container is stopped. An automatic immutable-image replacement mechanism must therefore be separately designed and approved; this decision neither selects a handoff mechanism nor authorizes removal of in-app updates.
- The five-architecture portability contract, full core functionality, trusted management access, Admin HTTPS default, independent Go service, common Compose deployment and unified storage requirements remain binding.
- Exact privilege implementation, process isolation, operation authorization/audit details, secure update mechanism, platform-specific exceptions and recovery behavior remain OPEN.
- No application code, capability set, host policy, Docker socket access, or running deployment has been changed; no security or runtime testing has been executed.

#### Required verification

Qualify the minimum approved privileges in actual runtime deployments for supported platforms and both networking modes as applicable. Review process identity and effective permissions, approved versus forbidden host operations, protected interfaces, capability discovery, and privilege escalation paths. Exercise unauthorized access, invalid requests, failure during a privileged task, and recovery; verify the independent Admin service and unrelated host services are not unnecessarily affected. Test approved lifecycle and firewall operations when their mechanisms are specified, including the absence of unapproved permanent containers. Record real evidence and resolve unavailable capabilities with the owner. Successful normal operation alone is not evidence of a correctly constrained privilege boundary.

### Q-014 — Internal process supervision and failure recovery

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Integrated Go application supervision: the management application owns child process lifecycle.
- B — Independent first-party Go supervisor: a small, separate first-party Go supervision process inside the same NPMi container manages independent Go Admin, NGINX and approved worker processes.
- C — Established third-party process supervisor inside the application container.
- D — Custom supervision architecture.

Advice presented: option B provides better separation between the administrative and traffic-serving processes without additional containers or another project's service supervisor. Expected behavior: NGINX failure leaves administration accessible and triggers an independent recovery attempt; Admin failure leaves existing NGINX traffic operational while the supervisor restarts Admin; analytics worker failure does not interrupt proxy traffic or administration; invalid NGINX configuration preserves the working configuration and reports the failure; repeated failures trigger bounded recovery attempts and degraded status; container shutdown is graceful.

#### Owner's verbatim answer

> Q-014 — My decision: Independent first-party Go supervisor

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DEP-056 | NPMi MUST implement its own independent first-party Go process supervisor inside the single application container. The management service and NGINX MUST be separate supervised service processes. The supervisor MUST NOT be integrated solely into the management application's lifecycle or replaced with a third-party service supervisor without explicit owner approval. | Source, build and runtime process-tree inspection establish first-party supervision, separate service lifecycles and one application container. |
| DEP-057 | The supervisor MUST own internal service startup, orderly shutdown, signal forwarding, child-process reaping, service lifecycle monitoring and bounded restart/backoff behavior. It MUST correctly fulfill PID 1 responsibilities where it is the container's initial process. | Exercise container startup, termination signals, repeated service restart, child/orphan process handling and graceful shutdown; inspect process state and logs for leaks, zombies and restart loops. |
| DEP-058 | Unexpected NGINX termination or inability to start MUST NOT by itself terminate, restart or disable the independent Admin service or cause a container-wide restart. The supervisor MUST support independent NGINX recovery attempts while truthful proxy status and direct administration remain available. | Terminate NGINX and inject persistent startup failure; observe uninterrupted authorized administration, actual process/container identities, independent recovery and accurate degraded status. |
| DEP-059 | Unexpected Go Admin process termination MUST NOT by itself terminate or restart healthy NGINX or interrupt existing working proxy traffic. The supervisor MUST independently attempt to recover the Admin process, provided necessary dependencies remain available. | Terminate the Admin process during continuous HTTP/HTTPS and approved stream traffic; verify NGINX process continuity and traffic behavior, then verify Admin recovery. |
| DEP-060 | Failure of an approved independent noncritical worker, including an analytics worker if implemented as such, MUST NOT by itself interrupt NGINX traffic or the independent Admin service. Failed features MUST be accurately identified rather than represented as healthy. | Inject worker termination and repeated worker failure; verify unaffected service continuity, bounded recovery and accurate worker/feature status. Worker inventory and implementation remain subject to later feature decisions. |
| DEP-061 | NPMi MUST preserve the working proxy configuration when a proposed NGINX configuration fails validation or activation and report the failure. Process supervision MUST NOT convert a configuration failure into an unnecessary container-wide restart or replace a valid configuration with an invalid candidate. | Submit invalid configuration and inject activation failure; compare effective configuration, data state, process lifecycles and ongoing traffic. Detailed configuration transaction design remains OPEN. |
| DEP-062 | Repeated service failures MUST use bounded recovery attempts and backoff, with truthful degraded status and actionable diagnostics. The supervisor MUST NOT indefinitely busy-loop, conceal service failures, or restart unaffected services solely because another process failed. | Force sustained service failure; observe retry behavior, CPU/resource use, logs and service-level health, and exercise the subsequently approved operator recovery procedure. Exact numeric limits remain OPEN. |
| DEP-063 | Independent process supervision MUST comply with the previously approved selective privilege boundaries, single-container deployment, portable shared codebase and independent Admin requirements. The supervisor MUST NOT become an unrestricted privileged command execution interface or implicitly authorize additional host access. | Review process identities, effective permissions, supervisor control interfaces and authorization; test rejected unauthorized operations and qualify applicable environments. |

#### Scope, restrictions and operational implications

- The supervisor is an internal process lifecycle component, not a separate container, permanent updater sidecar or host service. No external process or additional deployment is approved here.
- Options A and C are not the approved architecture. Do not substitute s6, supervisord, an integrated Admin-only supervisor or another third-party service supervision implementation without owner approval.
- Exact binary packaging, supervisor interface, process identities, privilege delegation, startup dependency ordering, shutdown deadlines, restart counts, backoff intervals, health probes, operator controls, and persistent diagnostic retention are OPEN. Do not invent approved numeric limits.
- An Admin outage may interrupt administration itself while that service recovers; DEP-059 concerns continuity of healthy existing traffic. An NGINX outage may interrupt proxied traffic while independent administration remains accessible. This does not promise uninterrupted operation during container, supervisor, kernel, host, network or shared dependency failure.
- Invalid configuration handling requires a separate transactional configuration policy; supervision alone does not provide atomic database/configuration changes or prove successful NGINX reload.
- A Docker healthcheck and internal component health are distinct. The later health policy must not cause a container restart solely because an independently recoverable component fails. External orchestrator behavior must be documented and qualified rather than assumed.
- Replacing an immutable container image remains a separate lifecycle/permission decision. This approval does not authorize a Docker socket, privileged mode, host updater or temporary update container.
- All prior requirements, including FND-006–008, FND-011, DEP-050–055 and platform qualification, remain binding.
- No supervisor code, binary, deployment, or runtime test has been produced by recording this decision.

#### Required verification

Run fault-injection and sustained-traffic tests on the approved release platforms and applicable networking modes. Verify separate process identities and restart boundaries; induce NGINX crash/startup failure, Admin crash, independent worker failure, invalid configuration, repeated crashes, and container termination. Observe actual service reachability, request/stream outcomes, PID and container continuity, bounded resource use, process cleanup and truthful diagnostics. Test approved access and privilege boundaries. Report evidence separately for each failure domain; do not treat documentation approval or a successful compilation as runtime qualification.

### Q-015 — Proxy configuration change and activation workflow

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A; draft/manual-apply workflows rejected.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Immediate validated Save and Apply only.
- B — Draft and manual Apply only.
- C — Both, with immediate Save and Apply as default.
- D — Custom configuration workflow.

Advice presented: support both workflows through one transactional validation and activation engine, with immediate Save and Apply as the default. The owner instead selected immediate Save and Apply exclusively to eliminate the additional opportunity for operator error created by drafts and manual activation. Option C was advice only and is not approved.

#### Owner's verbatim answer

> Q-015 — My decision: Immediate validated Save and Apply only
> Additional binding requirements: Draft and manual apply leaves too much room for error.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-001 | For ordinary NGINX-managed configuration changes, an explicit Save MUST initiate validation and activation as one operator-facing operation. Successfully saving a proxy host, redirect, stream or other approved traffic configuration MUST NOT require a second manual Apply action. | Exercise create, edit, enable, disable and delete operations for approved configuration types; verify each successful operation takes effect without a separate activation screen or action. Destructive actions remain subject to the later approved confirmation policy. |
| PRX-002 | NPMi MUST NOT introduce a persistent draft workspace, pending-change queue requiring manual application, separate manual deployment workflow or optional draft/batch-apply mode. The owner expressly rejects these workflows because they create opportunities for operator error. | Inspect UI, API contracts, persisted state model and ordinary configuration workflows; demonstrate absence of a second manual apply step or saved but unapplied operator drafts. |
| PRX-003 | NPMi MUST validate the complete effective candidate NGINX configuration before activation, including conflicts or dependencies involving existing configuration. Validation alone MUST NOT be represented as proof of successful runtime activation. | Submit invalid syntax, conflicts and invalid cross-object combinations; verify the candidate is rejected and the previous effective configuration remains operational. |
| PRX-004 | A successful Save MUST mean that the requested change has been committed and its activation verified, not merely written to the application database or configuration files. While work is in progress or activation is unverified, the UI/API MUST accurately report the actual state rather than claim success. | Inject validation, file-write, reload, process and verification failures; compare reported outcomes with durable state and actual NGINX behavior. Verify normal successful saves using live requests. |
| PRX-005 | Failed validation or activation MUST preserve or recover the last known-good committed configuration and protect unaffected services, consistent with DEP-061 and independent administration requirements. Failures MUST be actionable, must not silently discard prior working configuration, and must not require an operator to discover or manually apply an uncommitted change. | Fault-inject failures before, during and after attempted activation, including process termination and storage failures where applicable; verify preserved or recovered state, truthful diagnostics and traffic continuity wherever the underlying service remains available. |
| PRX-006 | The implementation MUST prevent conflicting concurrent saves, stale changes and interrupted operations from silently producing mismatched database, generated configuration and active runtime state. Internal candidate staging, transaction metadata and recovery records are allowed only as implementation necessities, not user-facing draft or manual-apply workflows. | Exercise simultaneous conflicting and nonconflicting saves, interrupted commits, restart during activation and retry behavior; verify consistent committed state and accurate status. Exact concurrency and recovery design remains OPEN. |
| PRX-007 | The normal configuration UX MUST minimize operator error and unnecessary steps. A user may edit an unsaved form, cancel it, correct validation errors or retry a failed Save; none of these may become an independently persisted pending deployment workflow. | Verify form cancellation, validation feedback, failed-save correction and successful save behavior; inspect navigation and API behavior for unapproved pending or draft workflows. |

#### Scope, restrictions and operational implications

- Option A is approved. Options B and C, including optional draft/batch activation, are rejected for ordinary proxy configuration workflows.
- Immediate Save and Apply means immediate initiation of the validated activation operation; it does not mean instant execution, blocking indefinitely, skipping validation, or guaranteeing activation under failed dependencies.
- Explicit confirmation before a destructive action, ordinary unsaved form state, internal temporary candidate configuration, transaction logs, known-good revisions and automated recovery are not the rejected draft workflow.
- A failed change must be distinguishable from active committed configuration. Retaining form inputs to help an operator correct a failed save must not be mistaken for a persisted deployable draft.
- Activation verification does not imply that every remote upstream must be online for a valid proxy definition to be saved. The precise distinction between configuration activation and upstream health will be specified separately.
- Imports, migration, cluster synchronization, configuration history, rollback of previously committed changes, and coordinated system maintenance are not decided by this answer. Their eventual workflows must respect the approved operator-error objective; do not invent an exception or additional manual activation step.
- Exact renderer, configuration storage, transaction protocol, locks, atomicity/recovery mechanism, activation probes, error presentation, reload strategy and NPMX propagation semantics remain OPEN.
- No application code, proxy configuration, database, production node or runtime environment has been modified or tested by recording this decision.

#### Required verification

Test successful saves for all subsequently approved NGINX-managed configuration types, and verify the active behavior rather than only inspecting generated files. Exercise invalid candidates, conflicting definitions, failed reload/activation, interrupted operations, concurrent saves and recovery after restart. Verify that the independent Admin service remains reachable during NGINX failures and that unaffected healthy traffic remains operational where technically possible. Confirm there is no separate operator-facing draft/pending/manual-apply workflow. Record actual configuration revision, database state, runtime observation and diagnostics for each test. Unresolved transaction and recovery semantics require further owner approval.

### Q-016 — Core proxy object types and baseline feature coverage

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Retain all familiar proxy categories: HTTP/HTTPS reverse proxy hosts, redirection hosts, explicit 404 hosts, configurable default/catch-all site behavior, and TCP/UDP streams.
- B — Consolidate 404 hosts and default-site behavior into routing rules.
- C — Universal routing configuration interface.
- D — Custom proxy configuration categories.

Advice presented: preserve distinct, purpose-specific object types rather than force fundamentally different traffic types into a universal editor. Share underlying configuration generation, validation and activation logic. This is functional continuity, not adoption of the legacy code, database schema or UI design.

#### Owner's verbatim answer

> Q-016 — My decision: Retain all familiar proxy categories

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-008 | NPMi MUST provide a dedicated Proxy Hosts category for named HTTP and HTTPS reverse proxy services, routing requests to configured upstream applications. | Create, edit, enable, disable and delete proxy hosts; verify actual HTTP and HTTPS forwarding and correct hostname selection with representative upstreams. |
| PRX-009 | NPMi MUST provide a dedicated Redirection Hosts category for redirecting designated HTTP/HTTPS host requests to configured destinations. | Exercise creation, modification, enable/disable and deletion; verify actual redirect responses and destination behavior according to the later approved redirect options. |
| PRX-010 | NPMi MUST provide a dedicated 404 Hosts category for deliberately returning HTTP 404 responses for designated hostnames. | Configure explicit 404 hosts and verify matching requests receive 404 without forwarding to an upstream; verify lifecycle operations and nonmatching-host behavior. |
| PRX-011 | NPMi MUST provide a dedicated Streams category supporting both TCP and UDP forwarding. Stream behavior MUST remain distinct from named HTTP routing and must honor the approved network mode and listener configuration. | Exercise real bidirectional TCP and UDP traffic, stream configuration changes and deletion, listener conflicts, and actual external reachability in applicable host/bridge modes. |
| PRX-012 | NPMi MUST provide a dedicated configurable Default Site capability for HTTP requests not matching an explicitly configured HTTP host. Default behavior MUST be distinguishable from explicit 404 hosts. | Configure approved default-site behaviors and verify unmatched requests receive the selected response while matched hosts retain their intended behavior. Specific choices remain OPEN. |
| PRX-013 | All approved object categories MUST provide purpose-appropriate configuration interfaces, validation and lifecycle management. Managed host and stream objects MUST support creation, editing, enabling, disabling and deletion; the default site MUST support configuration and applicable reset/change operations. | Inspect UI and API and execute each relevant lifecycle action, verifying actual runtime behavior. No particular navigation layout or form design is approved. |
| PRX-014 | All traffic configuration categories MUST use the approved immediate validated Save and Apply workflow, preserve working configuration on failure, and maintain independent administration. Shared underlying implementation MUST NOT require users to manage a generalized universal routing editor instead of the approved distinct categories. | Verify PRX-001–007 for each category, including invalid configurations, collisions, failed activation and independent Admin access. Review common configuration engine and category-specific validation. |
| PRX-015 | Migration from supported legacy NPM/NPMi deployments MUST preserve the behavior and relevant configuration of these approved categories. No category may be silently discarded or consolidated in a way that changes existing behavior. | Migrate representative legacy objects and compare configuration and traffic outcomes before and after. Exact supported versions, migration mapping and exceptions remain subject to later approval. |

#### Scope, restrictions and operational implications

- Options B and C are not approved. Explicit 404 hosts and Default Site must remain distinct user-facing capabilities; TCP/UDP streams must not be treated as ordinary HTTP reverse proxy hosts.
- Preserve familiar functional categories, not legacy UI design, database structure or application code. The previously approved clean-sheet Go architecture, NGINX Open Source engine, hybrid UI and branding remain binding.
- WebSockets, custom locations, advanced settings, access lists, load balancing, upstream failover, IPv4/IPv6, certificate behavior and other historical capabilities remain in the scope inventory and must be explicitly decided; they are not excluded by this decision.
- Exact redirect codes and URI handling, wildcard hostname matching, conflict rules, TLS/SNI behavior, default-site options, stream publication, PROXY protocol and per-object security settings remain OPEN.
- No application code, production configuration, release image or live node has been changed. No functional or runtime testing has been executed.

#### Required verification

Qualify every approved category and its applicable lifecycle operations with actual traffic, including matching and nonmatching HTTP hostnames, HTTP/HTTPS reverse proxy requests, redirect responses, explicit 404 responses, configurable default-site behavior, and bidirectional TCP/UDP streams. Test conflicting listener/host definitions and failed activation without losing last known-good state. Exercise legacy migration once its contract is approved and verify observed behavior rather than only checking generated configuration. Verify applicable network modes and supported platforms. Record test evidence and explicitly approved exceptions.

### Q-017 — HTTP/HTTPS proxy host configuration scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Familiar baseline configuration controls: domains, upstream scheme/address/port, WebSockets, certificate selection, Force SSL, access lists, custom locations, familiar security and caching controls.
- B — Expanded native configuration controls: all of A plus structured upstream Host header, TLS/SNI and verification controls, request/response header manipulation, timeouts, body limits, buffering, upstream HTTP version and client-IP forwarding trust controls.
- C — Minimal configuration controls; additional capabilities would require separate advanced configuration or explicit feature additions.
- D — Custom configuration requirements.

Advice presented: retain a simple ordinary host-creation workflow while exposing common production settings as validated structured controls in appropriate advanced areas. Avoid requiring raw NGINX directives for common tasks. The interactive UI concept and its example field values, tabs, toggles and layout were explicitly illustrative and not approved design or default values.

#### Owner's verbatim answer

> Q-017 — My decision: Expanded native configuration controls

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-016 | Proxy Hosts MUST support multiple domain names per host, configurable HTTP/HTTPS upstream scheme, hostname or IP address, and port. A straightforward baseline workflow MUST remain available without configuring every advanced option. | Create ordinary hosts and hosts with multiple names; verify actual forwarding to IPv4/IPv6 and DNS-named upstreams where applicable, hostname selection and input validation. |
| PRX-017 | Proxy Hosts MUST provide native WebSocket support, certificate association, Force SSL (HTTP-to-HTTPS redirect), access-list association, custom locations, and familiar security and caching controls with documented actual behavior. These capabilities MUST NOT require users to write raw NGINX directives. | Verify real WebSocket upgrades and bidirectional messaging, selected certificate presentation, redirect behavior, access decisions, location routing and the subsequently approved caching/security policies. |
| PRX-018 | Proxy Hosts MUST provide validated structured controls for the upstream Host header, TLS SNI and certificate/identity verification for HTTPS upstreams. The UI MUST distinguish the original request hostname, upstream hostname and explicitly configured override where supported. Verification settings MUST reflect actual upstream TLS behavior. | Exercise a virtual-host upstream, a TLS upstream requiring SNI, a valid matching certificate and invalid, untrusted or mismatched certificates; inspect actual upstream requests and verification outcomes. |
| PRX-019 | Proxy Hosts MUST support structured request and response header manipulation. Validate names, values and operations, reject malformed or injection-prone input, and preserve the subsequently approved security and forwarding policies. | Observe actual upstream request and downstream response headers for approved add/set/remove operations; test malformed inputs, conflicting rules and attempts to override protected trust boundaries. Exact operations and reserved-header rules remain OPEN. |
| PRX-020 | Proxy Hosts MUST expose configurable connection, read and send timeouts; request body-size limits; request and response buffering; and upstream HTTP protocol-version selection within qualified NGINX capabilities. | Use controlled upstream fixtures and requests to verify timeout behavior, body-size enforcement, streaming/buffering behavior and negotiated or observed upstream HTTP protocol version; reject invalid or unsupported settings. Exact units, limits, defaults and supported version choices remain OPEN. |
| PRX-021 | Proxy Hosts MUST expose configurable client-IP forwarding behavior with an explicit trust policy. NPMi MUST distinguish a directly observed peer address from forwarded identity, MUST NOT blindly trust arbitrary client-supplied forwarding headers, and MUST represent limitations of the approved network modes accurately. | Test direct and trusted-proxy requests, spoofed forwarding headers, IPv4/IPv6, applicable host/bridge modes and actual upstream header values. Exact trust-chain algorithms and settings remain OPEN. |
| PRX-022 | All approved common controls MUST be native, typed or otherwise structurally validated configuration fields with clear distinctions between inherited/default values and explicit overrides. Detailed controls MUST be organized so ordinary proxy host creation remains straightforward. No separate raw-directive editing requirement may be imposed for an approved structured control. | Inspect UI/API and validation; create a basic host without advanced configuration, then exercise structured overrides, reset behavior and invalid combinations. Specific layout, defaults and inheritance semantics remain OPEN. |
| PRX-023 | Every approved structured control MUST use the common immediate validated Save and Apply pipeline and preserve last known-good configuration on failure. Success MUST reflect verified activation and actual supported behavior, not merely rendered directives or stored fields. | Exercise PRX-001–007 for representative individual and combined controls; inject validation and activation failures, verify working traffic and independent Admin availability. |
| PRX-024 | The expanded proxy editor MUST preserve supported legacy proxy-host behavior during the later approved migration process and remain portable across approved deployment environments, subject only to explicit owner-approved exceptions. | Compare migrated behavior and configuration against representative source installations; execute feature tests on supported targets and document unresolved mappings rather than silently discarding legacy settings. |

#### Scope, restrictions and operational implications

- Option B includes the complete familiar baseline of option A. The minimal editor is not the approved scope.
- Structured settings must reflect real NGINX capabilities; upstream TLS certificate verification is distinct from encryption and SNI. Client-IP forwarding is distinct from the immediate transport peer address.
- The earlier interactive illustration does not approve defaults such as 10-second connection timeout, 60-second read/send timeouts, 100 MB body size, enabled WebSockets, security toggles, HTTP/2, buffering, or upstream HTTP version. Exact defaults and supported options require later decisions.
- Custom-location matching, path rewriting, inheritance/override semantics, HSTS, client-side HTTP versions, certificate issuance/renewal, caching and security feature semantics, access lists, raw advanced configuration, load balancing/failover, and header trust handling remain OPEN.
- The approved expanded scope does not authorize arbitrary raw NGINX configuration, new dependencies, an unbounded directive surface or a particular tab layout. No feature may be silently removed because it is not yet specified in detail.
- No application code, NGINX configuration, runtime environment or release image has been modified or tested.

#### Required verification

Exercise each approved structured control with real HTTP/HTTPS upstream fixtures, including DNS and IP addressing, TLS hostname verification and SNI, WebSockets, redirects, access policy, header manipulation, forwarding trust, buffering, body-size enforcement and timeout behavior. Verify combinations and conflicts and the approved immediate Save and Apply workflow. Compare actual requests, responses and upstream behavior with effective configuration. Qualify applicable platforms and network modes; verify legacy mappings once approved. Record test results and limitations without treating a rendered directive as sufficient evidence.

### Q-018 — Custom locations and path-based routing

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A; project-wide simplicity instruction recorded in GOV-002.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Familiar custom location functionality: validated literal path-prefix routing to separately configurable HTTP/HTTPS upstream scheme, address and port, with clear path preservation or prefix replacement and appropriate host-level inheritance.
- B — Expanded native path routing and per-location configuration: all of A plus exact and regular-expression matching, expanded rewriting and per-location overrides for relevant structured proxy and security controls.
- C — Restricted path routing functionality: route literal prefixes to the existing host upstream with limited rewriting.
- D — Custom location requirements.

Advice presented: option B would expose more advanced routing and per-location controls natively. The owner selected A instead, explicitly directing the project not to be overengineered. Option B is not approved.

#### Owner's verbatim answer

> Q-018 — My decision: Familiar custom location functionality
> Additional binding requirements: remember, we're not trying to overengineer the shit out of this project. SOME enterprise functionality. Not ALL enterprise.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-025 | Custom Locations MUST provide familiar literal path-prefix routing within an HTTP/HTTPS Proxy Host, using validated location paths. Multiple locations MUST be configurable on a host and actual routing MUST be predictable. | Create several distinct and overlapping prefix routes; issue matching and nonmatching requests; verify observed routing and rejection of conflicting or invalid definitions. |
| PRX-026 | Each custom location MUST support its own configurable HTTP/HTTPS upstream scheme, address and port, distinct from the main host upstream. | Route different paths under one hostname to different upstream fixtures; verify actual HTTP/HTTPS forwarding and behavior of the main host for unmatched paths. |
| PRX-027 | Custom Locations MUST provide clear, familiar path-preservation or prefix-replacement behavior. The operator MUST be able to understand the path sent to the upstream without composing raw NGINX directives for this baseline functionality. | Verify upstream request paths and query-string behavior for supported path options, including boundary and malformed input cases. Exact normalization and rewrite semantics remain OPEN. |
| PRX-028 | Custom Locations MUST inherit appropriate parent host settings and MUST NOT inadvertently bypass parent access or security restrictions. Preserve the applicable structured host controls approved in Q-017 without requiring an entire duplicate advanced editor for each location. | Test inherited access restrictions, applicable host controls and requests to both main and location-specific upstreams; verify unauthorized requests cannot use a custom location to bypass host policy. Exact inheritance mapping remains OPEN. |
| PRX-029 | Custom location changes MUST use the existing immediate validated Save and Apply workflow and common configuration engine, with working configuration preserved on failure. | Create, edit and remove custom locations; exercise invalid paths, conflicts, failed activation and independent Admin availability under PRX-001–007. |
| PRX-030 | The native location feature MUST remain within the approved familiar scope. Do not add a generalized routing-policy editor, native regex/exact-match mode, extensive per-location advanced override system or other enterprise routing extensions from option B without explicit owner approval. Apply GOV-002 to future feature proposals. | Review UI, API, implementation scope and feature traceability; verify straightforward creation and editing of familiar locations and absence of unapproved scope expansion. |
| PRX-031 | Preserve supported legacy custom-location configurations and behavior during the approved migration workflow. Any legacy behavior outside the approved native editor scope MUST be explicitly resolved rather than silently dropped or used as authorization for automatic scope expansion. | Compare representative migrated location behavior with legacy behavior; document unsupported mappings and obtain explicit owner resolution. |

#### Scope, restrictions and operational implications

- Option A is approved; option B is not approved, and the restricted option C is not approved.
- GOV-002 applies to the entire project, not only Custom Locations. Keep selected practical enterprise features; do not expand toward comprehensive enterprise feature parity. Already approved functionality remains binding.
- A familiar native location editor is not a decision about whether advanced raw NGINX snippets will be supported separately. Do not infer permission for regex or arbitrary directives from this decision.
- Exact prefix matching precedence, path and query-string normalization, inheritance mapping, upstream TLS settings and integration with later approved upstream pool functionality remain OPEN only where necessary to specify the approved feature. Avoid unnecessary additional operator choices.
- No code, proxy configuration, deployment or runtime test has been produced by recording this decision.

#### Required verification

Test real HTTP/HTTPS requests against distinct main and custom-location upstreams, including overlapping prefixes, matching/nonmatching paths, supported path preservation/replacement, inherited security and invalid configuration. Verify actual activation and known-good preservation on failure, legacy behavior when the migration contract is approved, and absence of unapproved native routing extensions. Review the practical simplicity requirement without reducing prior approved security and functionality.

### Q-019 — Upstream load balancing and failover

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A plus health checks. Active health-check functionality is required; routing integration and implementation details remain OPEN in Q-019A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Practical native load balancing and failover: optional multiple-upstream pools, weights, round robin, least connections, IP affinity, primary/backup failover, passive failure thresholds and timeouts.
- B — Expanded load balancing with active health checks: all of A plus application-level active HTTP probes with configurable endpoints and recovery thresholds.
- C — Single upstream only.
- D — Custom load balancing requirements.

Advice presented: retain practical NGINX Open Source load balancing and failover, preserving the straightforward single-upstream workflow. Avoid unnecessary additional services and comprehensive traffic orchestration. The owner explicitly added health checks to option A, so the earlier advice to omit active probes does not govern the approved scope.

#### Owner's verbatim answers, in chronological order

> a

Subsequent clarification, received before committing this decision:

> A, but I want health checks too.

The clarification is binding. Preserve all of A and include health checks beyond the passive failure detection already included in A. Do not infer approval of a separate controller or every implementation detail of option B.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-032 | Proxy Hosts MUST support optional multiple-upstream backend pools while preserving the straightforward single-upstream workflow. | Create and exercise single-backend and multi-backend hosts; verify actual request destinations and absence of a mandatory pool-management workflow for a single upstream. |
| PRX-033 | HTTP upstream pools MUST support round robin, weighted distribution, least connections and IP affinity using qualified NGINX Open Source capabilities. The configuration MUST expose compatible algorithm/parameter combinations and reject unsupported combinations rather than silently ignore them. | Use distinguishable backend fixtures to measure distribution, weight effects, concurrent connection selection and client affinity; exercise invalid combinations and accurate diagnostics. |
| PRX-034 | NPMi MUST support primary/backup failover, passive failure detection, and configurable supported failure thresholds and timeouts. | Simulate unavailable and recovered primary backends; verify actual backup selection and recovery under supported conditions. Distinguish passive observations from active probe results. |
| PRX-035 | Backend failures, timeouts and retry behavior MUST have documented and qualified semantics. NPMi MUST NOT silently enable unsafe replay of non-idempotent requests or imply that every failure is transparently recoverable. | Exercise connection failures, timeouts and representative idempotent/non-idempotent requests; inspect actual backend request counts and client-visible results. Exact retry defaults remain OPEN. |
| PRX-036 | Pool configuration changes MUST use the common immediate validated Save and Apply pipeline, preserve known-good configuration on failure and maintain independent administration. | Add, edit and remove backends; change supported algorithms; inject invalid configuration and activation failure; verify actual working configuration and Admin accessibility. |
| PRX-037 | NPMi MUST additionally provide active upstream health checks that can detect backend availability without relying on live customer traffic. Passive NGINX failure detection alone does not satisfy the owner's clarification. | With no client traffic, induce backend outage and recovery and verify actual scheduled probes and corresponding observed health transitions. Exact probe fields, protocol coverage, scheduling and traffic-control behavior remain OPEN. |
| PRX-038 | Health information MUST accurately distinguish observed probe results from passive request failures, unchecked/unknown status and actual routing eligibility. Do not display an untested backend as healthy or assert that a backend is removed from rotation unless actual NGINX behavior verifies it. | Test successful, failing, timed-out and unavailable probes, monitoring interruption and routing state; compare UI/API status with observed probe and traffic outcomes. |
| PRX-039 | Load balancing and health checks MUST retain the approved single-container, NGINX Open Source, shared-codebase, selective privilege and practical simplicity requirements. No permanent additional health-check controller container, NGINX Plus requirement or comprehensive orchestration subsystem is authorized. | Inspect dependency, process and deployment inventories; verify the approved features with the actual NGINX Open Source release and no unapproved runtime services. |
| PRX-040 | Preserve approved legacy load balancing behavior during migration; resolve any incompatible algorithm combinations, feature gaps or mappings explicitly rather than silently dropping them. | Migrate representative legacy pools and compare routing and failover behavior. Exact stream applicability and migration contract remain OPEN. |

#### Scope, restrictions and operational implications

- The approved functional scope is option A plus active health checks, not passive-only A or an unrestricted enterprise expansion. The owner has not selected a particular probe implementation or whether probe results automatically change routing eligibility.
- Official NGINX documentation distinguishes passive checks in Open Source from built-in periodic active health checks in NGINX Plus. NPMi retains NGINX Open Source; a suitable separately approved first-party health-check mechanism must supply active functionality.
- Native NGINX algorithm combinations have limitations; for example, backup parameters are not compatible with IP hash. Do not promise all settings work together or that passive failure thresholds behave identically for single-server and multi-server groups.
- No external controller, paid NGINX edition, service discovery, autoscaling, global traffic management, arbitrary probe scripting, or new library is approved.
- Health-check endpoints, intervals, timeouts, thresholds, TLS identity verification, alerting, single-upstream monitoring, stream checks, automatic backend exclusion/recovery, all-backends-unhealthy behavior and reload coordination require explicit resolution where needed. Avoid unnecessary configuration complexity under GOV-002.
- No application code, images, production nodes, or runtime tests have been changed or executed.

#### Required verification

Qualify actual distribution, affinity, weight effects, primary/backup behavior, passive detection, timeouts and retries against distinct upstream fixtures. Demonstrate scheduled active probes with zero client requests and observable failure/recovery. Verify status accuracy, applicable supported platform/network modes, immediate activation, and known-good preservation. Any automatic routing changes must be tested against actual NGINX behavior after explicit approval of Q-019A. Record native runtime evidence and legacy migration results when specified.

Official technical references checked 2026-11-29:
- https://docs.nginx.com/nginx/admin-guide/load-balancer/http-health-check/
- https://nginx.org/en/docs/http/ngx_http_upstream_module.html

### Q-019A — Active health checks and automatic failover behavior

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Active health checks with automatic failover and recovery: optional integrated checks of individual HTTP/HTTPS upstreams, including single-upstream monitoring, with configurable path, interval, timeout and consecutive failure/recovery thresholds. Automatically exclude failed pool members and reintroduce recovered members; preserve passive NGINX failover and report actual status.
- B — Active health monitoring only: equivalent probes and status visibility, but no health-driven changes to routing eligibility.
- C — Custom health check requirements.

Advice presented: option A offers proactive detection and automatic recovery without a separate health-monitoring container or comprehensive orchestration system. Implement integrated first-party Go checks while retaining NGINX Open Source and coordinating health-driven changes to avoid reload storms. Example health path, interval, timeout, thresholds and UI were illustrative and not approved defaults.

#### Owner's verbatim answer

> Q-019A — My decision: Active health checks with automatic failover and recovery

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-041 | NPMi MUST provide optional integrated first-party Go active health checks for individual HTTP/HTTPS upstreams, including members of load-balancing pools and ordinary single-upstream hosts. Checks MUST operate independently of incoming customer requests and MUST NOT require an additional container or paid NGINX edition. | With no client traffic, observe real periodic probes of single and multiple upstreams; inspect process/deployment inventory and actual probe outcomes. |
| PRX-042 | Health checks MUST expose straightforward validated configuration for the health path, check interval, request timeout, and consecutive failure/recovery thresholds, with documented defaults. Exact defaults and permitted ranges remain OPEN. | Change each setting, observe actual request timing and threshold transitions, and verify invalid values are rejected. |
| PRX-043 | When active checks are enabled for an upstream pool, a backend meeting the approved failure threshold MUST automatically become ineligible for new traffic. A backend meeting the approved recovery threshold MUST automatically become eligible again, subject to its configured enabled/disabled state and primary/backup role. No separate manual Apply action is permitted. | Run live traffic through distinguishable upstreams; induce failure and recovery without relying on traffic to trigger the checks; verify actual exclusion and reentry, configured roles, and no re-enabling of administratively disabled backends. |
| PRX-044 | Health-driven routing changes MUST use the approved validated configuration activation and recovery mechanism. Changes MUST be coordinated, bounded and resistant to flapping, stale probe results and conflicting operator edits. A probe result alone MUST NOT be treated as proof of successful routing activation. | Inject rapid state changes, concurrent configuration edits, delayed probe results and activation failures; verify actual routing, bounded activation behavior, preservation of known-good state and accurate status. |
| PRX-045 | NPMi MUST retain approved native passive failure detection and primary/backup behavior alongside active checks. A single-upstream health check MUST accurately report availability without implying an alternate backend or guaranteed uninterrupted service exists. | Exercise passive failures and active checks independently and together, including primary/backup pools and a failed single-upstream host; verify observed behavior and status. |
| PRX-046 | Management MUST clearly distinguish observed probe health, unknown or stale health, administratively disabled status, and effective routing eligibility. Monitoring interruption or failed routing activation MUST NOT be falsely reported as healthy or as successful exclusion/recovery. | Disable monitoring, stop or fail the probing component, inject activation failures and compare displayed/API status against actual probes and traffic destinations. |
| PRX-047 | Automatic health handling MUST preserve operator-defined configuration, independent administration, selective privilege boundaries and the single-container architecture. No external controller, additional permanent service deployment or unapproved dependency may be required. | Inspect deployment and dependency inventory; test probe errors and component failures while unrelated proxy traffic and Admin remain operational, consistent with the approved supervision requirements. |
| PRX-048 | The all-backends-unhealthy condition MUST have an explicit owner-approved policy before implementation. NPMi MUST NOT silently invent an alternate backend, report successful failover when no eligible backend exists, or leave an unresolved empty-pool condition that invalidates unrelated configuration. | After policy approval, fail all pool members and verify the selected client response/routing behavior, accurate diagnostics, recovery and unaffected host operation. |

#### Scope, restrictions and operational implications

- Option A is approved; monitoring-only B is not sufficient. Retain PRX-032–040 and all previously approved requirements.
- Health-driven changes are automatic operational state transitions, not persisted operator drafts or a second manual Apply workflow. Keep configured backend definitions distinct from current health-driven eligibility.
- The exact implementation for applying health state to NGINX Open Source remains OPEN; do not assume NGINX Plus features exist in Open Source or approve a reload mechanism by implication.
- Illustrative /health, 30-second interval, 5-second timeout, three consecutive failures and two consecutive recovery successes were not approved defaults.
- HTTP response acceptance, TLS identity checks, probe scheduling/concurrency, initial unknown state, stale health behavior, single-backend failure response, stream probe scope, notifications, and all-backends-unhealthy behavior remain OPEN where needed. Keep the configuration practical under GOV-002.
- No claim of uninterrupted existing connections or guaranteed failover is made when all backends or shared dependencies are unavailable.
- No application code, runtime test, production node, release image, or live routing configuration has been changed.

#### Required verification

Exercise scheduled checks without customer traffic, configured timing and thresholds, active and passive failure handling, real backend exclusion and reentry, administratively disabled backends, primary/backup semantics, single-backend monitoring, flapping and stale results, concurrent operator changes, activation failure and independent administration. Qualify applicable platforms and network modes. After the all-backends-unhealthy policy is approved, test total backend loss and recovery. Record observed request destinations, probe results, effective configuration revisions and component status; documentation approval is not runtime evidence.

### Q-019B — Behavior when all upstreams are unhealthy

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A with customizable branded 503 pages.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Return HTTP 503 Service Unavailable until an eligible backend recovers; continue health checks and automatically restore traffic.
- B — Attempt health-failed backends as a last resort while continuing health checks.
- C — Custom outage behavior.

Advice presented: return a predictable 503 response rather than attempt traffic to backends already classified as unhealthy. Continue checks and automatically restore eligible routing on recovery; keep unrelated proxy hosts and independent Admin operational. The owner additionally specified custom branded 503 pages.

#### Owner's verbatim answer

> Q-019B — My decision: Return 503 until a backend recovers
> Additional binding requirements: 503 pages can be custom branded pages.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-049 | When active health checks determine that every backend in an affected HTTP/HTTPS upstream pool is unhealthy and no eligible backend remains, NPMi MUST return HTTP 503 Service Unavailable for new requests until eligible routing is restored. It MUST NOT intentionally send new traffic to health-excluded or administratively disabled backends as a last resort. | Fail every configured pool member, wait for the configured health thresholds and verified routing activation, then issue requests. Verify actual HTTP 503 responses and no new customer requests to excluded backends. Health probes are not customer requests. |
| PRX-050 | Active checks MUST continue during total backend outage. When a backend satisfies the approved recovery threshold and is otherwise eligible under the operator configuration, NPMi MUST automatically restore traffic using the validated activation workflow, without manual Apply. | Recover an eligible backend and observe probes, threshold transition, actual routing restoration and UI/API status; verify a disabled backend is not automatically enabled. |
| PRX-051 | The total-outage response MUST support custom branded 503 pages. NPMi MUST retain a usable built-in fallback page when no custom page has been configured. Custom branding MUST preserve the actual HTTP 503 status; it MUST NOT convert an outage into a successful HTTP 200 or require the failed upstream to render the response. | Configure a representative branded page, induce a total outage, inspect the returned status, body and branding, and repeat with no customization and with unavailable custom-page material. Verify that a functioning local fallback remains available. |
| PRX-052 | Outage handling and branded page delivery MUST preserve valid effective NGINX configuration, unrelated healthy proxy traffic and independent Admin availability. Failures in page configuration or activation MUST preserve the last known-good configuration and be accurately reported. | Induce a pool-wide outage while exercising another host and the Admin UI; submit invalid page configuration and inject activation failure. Verify unaffected services and known-good preservation. |
| PRX-053 | NPMi MUST distinguish complete upstream outage, health-check failure, effective routing activation failure and actual recovery in management status. It MUST NOT claim successful failover when no eligible backend exists or claim recovery solely because a probe succeeds. | Observe status during total failure, monitoring interruption, recovery threshold transitions and failed activation; compare status with actual client responses and request destinations. |

#### Scope, restrictions and operational implications

- Option A resolves PRX-048 for HTTP/HTTPS upstream pools. Option B is not approved. Continue PRX-032–047 and all previously approved requirements.
- Custom branded 503 pages are explicitly approved functionality, not merely a suggestion. Exact customization method, global versus per-host scope, supported assets, template variables, page preview, access controls and storage format remain OPEN. Do not infer approval for arbitrary script execution, a full website builder, external asset dependencies or customization of every other HTTP status.
- The built-in fallback is a practical requirement for the approved default 503 behavior and must not depend on the availability of an upstream application. Exact fallback design and branding remain subject to UI decisions.
- This decision concerns new HTTP/HTTPS requests once the health-driven total-outage state is activated; it does not guarantee the survival of already established connections or replace normal upstream error handling before health thresholds are reached.
- The exact behavior for single-upstream monitoring, TCP/UDP stream failure, Retry-After headers and unrelated HTTP errors remains OPEN. Do not apply HTTP 503 responses to arbitrary Layer 4 protocols.
- No application code, error page, production routing configuration, release image, or runtime test has been changed or produced by recording this decision.

#### Required verification

Fail all members of a configured upstream pool and verify that new HTTP/HTTPS requests return 503 once the total-outage state is active, that health probes continue, and that excluded backends receive no new customer traffic. Test built-in and approved branded pages, fallback behavior and actual status codes. Recover an eligible member and verify automatic traffic restoration. Exercise activation failures, independent Admin and unrelated healthy traffic, including applicable host/bridge networking and supported environments. Record actual response, probe, routing and configuration evidence.

### Q-020 — Custom error and default-site page branding

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Custom branded 503 pages only; other error pages and Default Site remain separate.
- B — Shared error page and Default Site customization: one reusable facility for NPMi-generated 403, 404, 502, 503 and 504 responses and the Default Site, including built-in pages, basic branding fields, optional self-contained static HTML upload, global defaults and optional per-host overrides where applicable.
- C — Custom page branding requirements.

Advice presented: use a simple shared facility instead of separate editors for each status. Preserve HTTP status codes and upstream application responses by default. Do not turn NPMi into a website builder or execute dynamic server-side templates. The sample built-in and custom page designs were illustrative, not approved visual designs.

#### Owner's verbatim answer

> Q-020 — My decision: Shared error page and Default Site customization

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-054 | NPMi MUST provide one reusable page customization facility for its own generated HTTP 403, 404, 502, 503 and 504 responses and the configurable Default Site. Dedicated 404 Hosts, Default Site behavior, and upstream outage semantics MUST remain distinct functional capabilities. | Configure and exercise every supported generated response and the Default Site; verify distinct routing behavior and use of the common customization facility. |
| PRX-055 | The facility MUST provide built-in pages and straightforward native branding controls for logo, title, message and colors, without requiring HTML authoring for ordinary customization. | Configure representative branding using only the built-in fields; request each applicable response and verify actual rendered branding. |
| PRX-056 | Administrators MUST be able to upload a self-contained static HTML page for advanced branding. This MUST NOT introduce a general website builder, dynamic server-side template execution or an additional application container. Custom pages MUST be handled as untrusted content; no implicit permission to execute arbitrary scripts or serve uploaded pages on the privileged management origin is granted. | Upload and deliver a representative self-contained static page; test malformed content, unsafe inputs, management-origin isolation and unauthorized access according to the later approved content security policy. |
| PRX-057 | NPMi MUST support global page defaults and optional per-host page selection or overrides where applicable. Ordinary proxy creation MUST NOT require selecting custom pages; the global or built-in behavior applies when no override is configured. | Configure global branding and distinct applicable per-host overrides; verify actual page selection for matching hosts and the Default Site, including removal of overrides and fallback. |
| PRX-058 | Custom error pages MUST preserve their actual HTTP status codes and the relevant security or outage behavior. A branded error response MUST NOT become HTTP 200, bypass access restrictions or depend on the failed upstream to render. Default Site status behavior remains governed by its selected response configuration. | Induce each supported NPMi-generated error, verify HTTP status and rendered body, exercise access restrictions and total upstream outage, and confirm locally available fallback behavior. |
| PRX-059 | Upstream application error responses MUST be preserved by default. NPMi MUST NOT automatically intercept and replace an application's own error page merely because a custom NPMi page exists for the same status code. Any optional upstream interception requires separate explicit approval. | Return distinguishable upstream-generated 403, 404, 502, 503 and 504 responses and verify their preservation; separately induce NPMi-generated errors and verify selected branding. |
| PRX-060 | Missing, unreadable or invalid custom-page material MUST NOT prevent a valid built-in fallback response or corrupt working traffic configuration. Page configuration MUST use applicable immediate validated Save and Apply requirements, preserve known-good state on activation failure, and protect independent administration and unrelated healthy traffic. | Test unavailable assets, invalid uploads, failed activation, restart/recreation and unrelated traffic; verify truthful diagnostics, fallback and persistent state. |
| PRX-061 | The shared customization facility MUST remain practical and consistent with GOV-002, with common implementation and no separate editor architecture for each error status, unnecessary runtime services, or unapproved dependency or enterprise CMS expansion. Persistent branding assets MUST respect the approved unified storage, security and lifecycle contracts. | Review feature scope, UI/API, process/dependency inventory, storage ownership and persistence; exercise both supported storage methods and approved backup/restore behavior when specified. |

#### Scope, restrictions and operational implications

- Option B is approved and expands PRX-051; it does not replace the 503 outage and recovery policy of PRX-049–053 or the distinct categories approved in PRX-010 and PRX-012.
- Supported error codes are 403, 404, 502, 503 and 504. Other status codes and dynamic template systems are not implicitly approved.
- Exact built-in visual designs, branding field limits, accepted file formats and sizes, static asset packaging, sanitization/content-security policy, management preview isolation, selection precedence, permission boundaries and serving mechanism remain OPEN where necessary.
- A custom page must remain usable during the relevant upstream failure. No external service or asset dependency may be mandatory for delivery.
- This decision does not authorize arbitrary active code execution, a general website editor, automatic upstream-error interception, or a particular raw NGINX configuration mechanism.
- No application code, page assets, release image, production configuration or runtime tests have been changed or produced.

#### Required verification

Generate each approved NPMi error status and Default Site response using real requests; verify default, branded, uploaded-static and applicable per-host page behavior, actual status codes, upstream-generated error preservation, security enforcement and local fallback. Exercise invalid/missing material, failed activation, management-origin isolation and authorization according to the approved implementation. Verify unrelated traffic and independent Admin operation during upstream outages, persistent asset behavior across recreation, and applicable supported environments. Review GOV-002 compliance. Record actual runtime evidence.

### Q-021 — Advanced NGINX configuration

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Retain familiar Advanced NGINX configuration: optional per-object raw NGINX directives in documented applicable contexts, restricted to explicitly authorized administrators, validated and immediately applied, with unsafe or unsupported directives rejected.
- B — Structured native configuration only; explicitly resolve migration of legacy snippets.
- C — Custom advanced configuration requirements.

Advice presented: retain the familiar Advanced field as an optional escape hatch for unusual legitimate proxy requirements rather than building dedicated controls for every possible directive. Keep it administrator-controlled and scoped to the relevant context, with complete configuration validation and protection of unrelated services and the host. Syntax validation alone is not a security boundary. The example editor and its contents were illustrative, not approved UI or default configuration.

#### Owner's verbatim answer

> Q-021 — My decision: Retain familiar Advanced NGINX configuration

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-062 | NPMi MUST retain the familiar optional Advanced configuration field for administrator-authored NGINX directives in documented applicable managed-object contexts. Ordinary proxy configuration MUST remain possible using approved structured controls without raw directives. | Create and edit a representative supported object with and without an Advanced snippet; verify the permitted directive changes actual request behavior, and confirm ordinary creation needs no snippet. |
| PRX-063 | Editing and activation of Advanced directives MUST be restricted to explicitly authorized administrators. The mechanism MUST respect object-level authorization where applicable and MUST NOT expose arbitrary shell execution, unrestricted nginx.conf editing or unrestricted host-file access. | Test UI and direct API operations as authorized and unauthorized users; exercise attempts to escape the permitted context or invoke unapproved execution/file access. Exact role and permission model remains OPEN. |
| PRX-064 | The Advanced mechanism MUST reject unsupported, context-invalid or unsafe directives and combinations that could compromise management, host privileges, unrelated routes or controlled configuration. Syntax validity alone MUST NOT be treated as proof of safety. | Test supported snippets and syntactically valid but prohibited constructs, context escapes, nested directives, include/file references and attempts to bypass controlled security boundaries; verify rejection with actionable diagnostics. Exact permitted contexts and directive policy remain OPEN. |
| PRX-065 | Advanced snippets MUST pass full effective candidate configuration validation and the approved immediate Save and Apply pipeline. Failed validation or activation MUST preserve or recover last known-good state, report the failure truthfully and preserve independent administration. | Exercise valid and invalid snippets, cross-object conflicts, activation failures and interrupted saves; inspect actual effective configuration and unrelated traffic. |
| PRX-066 | Interactions between structured settings and Advanced directives MUST be deterministic and documented. Conflicting or unsafe combinations MUST NOT silently override approved security controls or produce a misleading UI representation of active behavior. | Test duplicate and conflicting settings, permitted customizations and security-sensitive overrides; compare actual NGINX behavior with configuration and diagnostics. Exact precedence and conflict policy remain OPEN. |
| PRX-067 | Legacy NPM/NPMi Advanced snippets MUST be assessed during the approved migration workflow. Compatible snippets and behavior MUST be preserved; unsafe, unsupported or context-incompatible snippets MUST be explicitly identified and resolved rather than silently discarded, activated or weakened. | Migrate representative valid, conflicting and unsupported snippets; verify behavior for compatible cases and safe handling/reporting for unresolved cases. |
| PRX-068 | Advanced configuration MUST remain a practical scoped escape hatch using NGINX Open Source and the existing first-party configuration engine. It MUST NOT introduce an unrestricted global configuration editor, arbitrary command runner, plugin platform, additional permanent service or an unapproved dependency. | Review UI/API scope, runtime inventory and implementation traceability against GOV-002, the approved selective privilege model and independent supervision requirements. |

#### Scope, restrictions and operational implications

- Option A is approved. Structured-only option B is not the approved scope. PRX-016–024 and PRX-025–031 remain binding; the Advanced field does not authorize replacement of native fields or expanded native location functionality.
- A raw NGINX snippet is privileged configuration input, not an ordinary escaped text field. Treat it as untrusted input to the management/configuration engine even when supplied by an authenticated administrator.
- Exact per-object and location contexts, directive allowlist or other constrained policy, parsing mechanism, handling of nested blocks and includes, conflict/precedence rules, resource limits, authorization granularity and legacy compatibility remain OPEN where material. No specific parser, library or sandbox is approved.
- The example proxy_read_timeout and proxy_buffering directives do not establish defaults or approve arbitrary overrides of the structured fields.
- Do not claim complete compatibility with every legacy snippet or all NGINX directives; any limitation affecting approved functionality requires explicit owner resolution.
- No application code, NGINX configuration, release image or running deployment has been changed or tested.

#### Required verification

Qualify actual behavior of approved Advanced directives in their permitted contexts and demonstrate normal structured configuration without snippets. Exercise authorization, context boundaries, syntactically valid prohibited input, unsafe file or execution requests, security bypass attempts, cross-object conflicts, failed activation and interrupted changes. Verify preservation of known-good state, unrelated traffic and independent Admin availability. Test legacy snippet migration after its contract is approved. Record actual runtime and security evidence; successful nginx syntax validation is insufficient.

### Q-022 — Proxy access lists

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A, extended to permit multiple access lists on one host with alternative access grants. Cross-list deny and authentication conflict semantics remain OPEN in Q-022A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Retain complete familiar Access List functionality: reusable IPv4/IPv6 allow/deny rules, CIDRs, optional HTTP Basic Authentication, require-both or satisfy-either behavior within a list, association with compatible HTTP proxy hosts, clear default decisions and appropriate inheritance by custom locations.
- B — IP and CIDR restrictions only.
- C — Custom Access List requirements.

Advice presented: preserve familiar reusable access lists without building an enterprise identity platform. Keep proxy access controls separate from the Admin account system, management trusted networks and host firewall. The illustrated configuration, example networks and credentials were not approved defaults.

#### Owner's verbatim answer

> Q-022 — My decision: Retain complete familiar Access List functionality
> Additional binding requirements: I would like to be able to assign multiple access lists to hosts though too. So for example, if I have an inside list, and an outside list, and both need access to a host, I want to give both access.

The owner explicitly requires many-to-many list assignments, including authorization of either of two independently permitted client groups on the same host. Requiring a client to satisfy every assigned list would fail this example. Do not infer that explicit deny rules, authentication requirements or malformed lists may be bypassed; their interactions require the focused decision in Q-022A.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-069 | NPMi MUST provide reusable HTTP proxy Access Lists with IPv4 and IPv6 address/CIDR allow and deny rules, clear effective default allow/deny behavior, and optional HTTP Basic Authentication using locally managed access-list credentials. | Create representative lists and verify actual allowed/denied requests, IPv4/IPv6 and CIDR matching, default decisions, authentication challenges and credential verification. |
| PRX-070 | Each Access List MUST support selectable require-both and satisfy-either behavior when both network restrictions and HTTP Basic Authentication are configured. The list's internal policy MUST be evaluated according to the selected mode; do not conflate within-list conditions with between-list assignment semantics. | Exercise valid/invalid credentials from permitted and unpermitted addresses in both modes; compare actual access decisions and challenge behavior with the configured policy. |
| PRX-071 | Access Lists MUST support many-to-many assignments: a list may be reused on multiple compatible HTTP proxy hosts, and a single compatible host MUST be able to reference multiple distinct Access Lists simultaneously. Operators MUST NOT have to duplicate rules or merge their Inside and Outside lists into a new combined list. | Create independent Inside and Outside lists, assign both to Host A, reuse Inside on Host B, and verify persistent assignments and actual traffic behavior for each host. |
| PRX-072 | Multi-list assignments MUST support alternative access grants. In the owner's Inside/Outside example, a client permitted by either list's network policy MUST be able to access the host when its applicable requirements are satisfied and no subsequently approved overriding restriction applies. A client MUST NOT be required to match both disjoint permitted networks. A client authorized by neither list MUST NOT gain access merely because multiple lists are attached. | With disjoint test CIDRs and no explicit cross-list deny conflict or extra authentication requirement, verify an Inside client and an Outside client are both permitted on Host A, a third client is denied, and Outside is denied on Host B when only Inside is assigned. Repeat with IPv6. |
| PRX-073 | The effective multi-list policy MUST be deterministic, understandable, and enforceable. Explicit denies, default/no-match outcomes, list-specific credentials, mixed authentication modes and conflicting rules MUST have an explicitly approved composition policy before implementation; list ordering MUST NOT silently create an unapproved authorization outcome. | After Q-022A and any material follow-up approval, test overlapping CIDRs, explicit denies versus grants, unmatched clients, mixed credential/network policies, duplicate assignments and ordering changes; verify actual outcomes against the documented policy. |
| PRX-074 | NPMi MUST allow administrators to view, add and remove multiple Access List assignments on a host using straightforward native controls. Referenced list edits MUST update all affected hosts through the approved validated activation workflow without requiring individual manual Apply actions. Deletion or disabling of a referenced list MUST NOT silently make a protected host public. | Assign, remove, edit and reuse lists; exercise referenced-list deletion, failed activation and concurrent changes; verify consistent effective protection, actionable diagnostics and known-good recovery. Exact deletion and empty-assignment handling remain OPEN. |
| PRX-075 | Applicable custom locations MUST inherit parent host Access List protection under PRX-028. Access Lists MUST honor the approved source-address trust policy, distinguish actual peers from trusted forwarded identities, and MUST NOT allow spoofed headers to bypass protection. | Request protected main and custom paths from allowed and denied IPv4/IPv6 sources; exercise direct and trusted-proxy traffic, forged headers, and applicable host/bridge source-visibility limitations. |
| PRX-076 | Access-list credentials MUST be protected, separate from Admin authentication, and never exposed in ordinary diagnostics or readback. NPMi MUST communicate the risks of sending Basic Authentication credentials over plaintext HTTP. Exact credential hashing/storage, TLS policy and challenge semantics remain OPEN. | Inspect credential storage, logs and API responses; test authorized credential management and authentication behavior, including plaintext-use warnings and later approved TLS enforcement. |
| PRX-077 | Access List configuration and assignments MUST use immediate validated Save and Apply, preserve last known-good protection on failure, support approved legacy migration and remain within GOV-002. No enterprise identity provider, arbitrary policy language, permanent additional container or mandatory access-list configuration for ordinary public hosts is authorized. | Exercise public hosts and protected hosts, invalid policies, failed activation, persistent assignments, migration of existing single-list associations and dependency/runtime inventory. |

#### Scope, restrictions and operational implications

- Option A is approved with the explicit many-to-many extension. Option B is not approved.
- A list's internal require-both/satisfy-either setting is distinct from composing multiple lists on the same host. A global satisfy-any switch must not accidentally mix conditions from separate lists to grant access that no individual list authorizes.
- A default deny or no-match result from an Inside allowlist must not automatically invalidate an independent Outside grant in the owner's example. Explicit deny rules that overlap an independent grant are a separate question.
- Multiple assignments are a functional requirement, not approval of concatenating NGINX allow/deny directives or multiple independent auth files without examining their actual semantics. NGINX access rules, Basic Authentication and satisfy behavior do not by themselves establish arbitrary reusable policy composition. The actual implementation must be qualified and remain within the first-party single-container architecture and selective privilege policy.
- No LDAP, SAML, OIDC, external identity provider, nested lists, group hierarchy, general policy scripting or independently deployed authorization service is approved.
- Exact rule ordering within a list, explicit cross-list deny precedence, Basic Authentication credential combination and challenge behavior, hashing/storage, TLS handling, referenced-list removal, authorization granularity and migration mapping remain OPEN where material. Avoid unnecessary per-host policy modes under GOV-002.
- No application code, credentials, live access rules, NGINX configuration, deployment or runtime tests have been changed.

#### Required verification

Qualify the familiar single-list functionality, internal require-both/satisfy-either behavior and multi-list assignments with real HTTP/HTTPS requests. Include the owner's disjoint Inside/Outside scenario, a host reusing only one list, an unmatched source, IPv4/IPv6, applicable custom-location inheritance, trusted forwarding and spoofing resistance. After the remaining composition policy is approved, exercise explicit deny conflicts and mixed authentication cases. Verify changes propagate to all referencing hosts through validated activation, persistence, failure recovery and legacy migration. Record actual authorization decisions and status codes; UI assignment alone does not prove enforcement.

### Q-022A — Multiple Access Lists: grant and deny precedence

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A, with mandatory unordered multi-select/tag-box assignment UI.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Any assigned list can independently grant access; applicable explicit deny takes precedence across lists; implicit/default no-match denial is not a global veto.
- B — Independent grants; explicit denies affect only their own list and cannot veto another list's independent grant.
- C — Custom Access List precedence policy.

Advice presented: A provides a simple, order-independent fail-closed rule for cross-list conflicts while permitting the owner's Inside/Outside scenario. Evaluate each list's internal network and authentication conditions independently; do not combine partial conditions across separate lists to manufacture a grant. Exact identification of an applicable explicit deny under the within-list policy, including satisfy-either authentication, remains to be resolved without silently changing approved single-list behavior.

#### Owner's verbatim answer

> Q-022A — My decision: Any list can grant access, explicit deny takes precedence
> Additional binding requirements: but it shouldn't be an ordered check list, the field realistically should be a multi-select/tag box.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-078 | When multiple Access Lists are attached to a host, any individually satisfied list MAY grant access, but an applicable explicit network deny in an assigned list MUST take precedence over grants from other assigned lists. | Assign two lists with overlapping grants and an applicable explicit deny; verify real requests are rejected even when another list independently grants access. |
| PRX-079 | A default denial or lack of a matching grant within an individual list MUST NOT act as a cross-list veto. If none of the assigned lists grants access, the request MUST be denied. The owner's disjoint Inside/Outside example MUST work without combining or duplicating the lists. | Test clients in either allowed network, a client in neither, and a client subject to a deliberate applicable deny; repeat with IPv4 and IPv6. |
| PRX-080 | Each list's configured require-both or satisfy-either policy MUST be evaluated independently. Partial IP and credential conditions from different lists MUST NOT be merged to construct an authorization that no individual list grants. Preserve approved single-list semantics; the exact within-list deny identification and authentication conflict handling remain OPEN where material. | Test mixed network/credential policies, invalid credentials, cross-list partial matches and overlapping explicit denies against the subsequently approved internal evaluation semantics. |
| PRX-081 | Host Access List associations MUST be unordered and deterministic. Changing selection, insertion, display or persistence order MUST NOT change the effective access decision. Do not add a host-level list-priority setting or ordered evaluation workflow. Duplicate assignments MUST NOT create duplicate effective rules or alter authorization. | Submit permutations and duplicates of the same list identifiers via the UI and API; verify equivalent persisted assignments, effective policy and actual request outcomes. |
| PRX-082 | The Proxy Host Access List assignment field MUST be an accessible multi-select/tag-box control: users can select multiple existing reusable lists, see their current selections as individually removable tags, and add/remove assignments without an ordered checklist, priority numbers or drag-and-drop ordering. | Demonstrate selection of Inside and Outside in a single field, removal of either selected tag, and persistence after successful Save/reopen; inspect the absence of ordering controls. Exercise keyboard selection/removal, accessible names, focus behavior and narrow-screen usability. |
| PRX-083 | The multi-select MUST clearly identify available and currently assigned lists, prevent accidental duplicate selection, and respect the approved authorization and immediate validated Save and Apply workflow. Editing the field before Save is ordinary unsaved form state, not a persisted draft. Changes MUST NOT silently make an existing protected host public due to a missing/deleted reference or activation failure. | Exercise available selections, duplicate prevention, missing/deleted references, unauthorized modification, cancellation, successful Save and failed activation; verify last known-good access policy and clear feedback. Exact intentional empty-assignment/removal confirmation policy remains OPEN. |
| PRX-084 | The same effective policy MUST apply across UI and API changes, inherited custom locations, supported network modes and legacy single-list migrations. The multi-select and deny precedence MUST be implemented without an unnecessary ordered policy editor or additional permanent service. | Compare actual authorization decisions after UI/API assignment, location inheritance and migration; exercise source-address spoofing resistance and inspect architecture against GOV-002 and prior approved requirements. |

#### Scope, restrictions and operational implications

- Option A is approved. Option B is not approved. The ordering restriction specifically applies to the set of lists assigned to a host; it does not itself decide how individual network rules within one list are evaluated.
- The approved multi-select/tag box supersedes any illustrative single-list dropdown or checklist for host assignment. Its selected tags represent membership, not priority. Exact layout, tag styling, search behavior and interaction details remain subject to the approved UI design process.
- Preserve PRX-069–077, independent list reuse, explicit cross-list deny precedence, and the distinction between explicit deny and default/no-match denial.
- Exact effective explicit-deny identification under within-list rule ordering and satisfy-either authentication, Basic Authentication challenge/credential storage behavior, intentional removal of all assignments and referenced-list deletion remain OPEN where material. No rule-composition runtime mechanism, NGINX auth subrequest architecture, additional dependency or service is approved.
- No application code, UI implementation, credentials, live access rules, deployments or runtime tests have been changed.

#### Required verification

Execute real authorization tests for disjoint Inside/Outside grants, no grant, explicit overlapping denies, mixed credential/network policies and permutations of the same assigned lists. Verify that an implicit denial never acts as a global veto, that no partial conditions are merged across lists, and that applicable explicit denies cannot be bypassed by another list. Qualify the multi-select/tag-box workflow including keyboard access, removal, duplicate prevention, Save/reopen and error recovery. Compare UI/API state with actual enforcement, inherited custom locations, supported platform/network behavior and approved legacy migration. Record real evidence, including unresolved internal-policy semantics before implementation.

### Q-023 — Redirection Host functionality

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Familiar practical Redirection Hosts: multiple source domains, HTTP/HTTPS destination URL, standard redirect status codes 301, 302, 303, 307 and 308, optional path/query preservation, certificate selection and Force SSL where applicable.
- B — Expanded conditional redirection functionality: all of A plus conditional path/regex, header and query matching and multiple destinations.
- C — Custom redirection requirements.

Advice presented: retain straightforward domain redirects with configurable status codes and path preservation without building an extensive conditional redirection engine. The interactive URL example was illustrative, not a fixed configuration or approved visual design.

#### Owner's verbatim answer

> Q-023 — My decision: Familiar practical Redirection Hosts

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-085 | NPMi MUST retain a dedicated Redirection Hosts category supporting multiple source domain names per object and a validated HTTP or HTTPS destination URL. Ordinary redirects MUST NOT require a reverse-proxy upstream or raw NGINX directives. | Create a redirect for several source names; issue real HTTP/HTTPS requests and verify the configured destination, correct matching and absence of unintended proxy forwarding. |
| PRX-086 | Redirection Hosts MUST provide selectable HTTP status codes 301, 302, 303, 307 and 308, with understandable descriptions of permanent versus temporary behavior and method-preserving semantics. The selected code MUST be the actual HTTP response status. | Request each configured redirect and inspect the response status and Location header; exercise representative GET and POST requests and verify documented client-facing redirect semantics without claiming control over arbitrary client behavior. |
| PRX-087 | Redirection Hosts MUST offer an explicit option to preserve the incoming path and query string in the destination. When disabled, requests MUST use the configured destination URL without appending the incoming path or query. Enabled behavior MUST be predictable and validated; exact joining behavior for destination URLs already containing paths or queries remains OPEN. | Exercise both settings with ordinary and encoded paths, query strings, and destination URLs with existing components once their semantics are approved; verify actual Location values and rejection of unsafe or ambiguous inputs. |
| PRX-088 | Redirection Hosts MUST support certificate selection and Force SSL where applicable, consistent with the later approved certificate lifecycle and listener requirements. Source-side HTTPS and any HTTP-to-HTTPS transition MUST NOT be conflated with the configured destination URL scheme. | Exercise source HTTP and HTTPS requests with valid configured certificates and Force SSL enabled/disabled; inspect actual redirect chains, source certificate and destination behavior. Exact Force SSL sequencing remains OPEN. |
| PRX-089 | Redirection Hosts MUST support create, edit, enable, disable and delete operations through the common immediate validated Save and Apply workflow. Validate supported URL schemes, malformed inputs, hostname conflicts and detectable redirect loops; preserve known-good configuration when activation fails. | Exercise all lifecycle actions, invalid targets, direct self-redirect cases, hostname conflicts and activation failure; verify real routing, unrelated traffic and independent Admin availability. Do not claim detection of arbitrary remote redirect chains. |
| PRX-090 | Native Redirection Hosts MUST remain within the familiar practical scope under GOV-002. Do not introduce native regex/conditional redirect rule editors, header/query matching engines, multiple conditional destinations, extra services or unapproved dependencies. Preserve supported legacy redirect behavior and explicitly resolve incompatible mappings. | Review UI/API and runtime inventory; verify straightforward host creation, absence of unapproved native conditional routing, and legacy migration behavior once the migration contract is approved. |

#### Scope, restrictions and operational implications

- Option A is approved; option B is not approved. This does not independently decide the permitted Advanced NGINX contexts or approve arbitrary conditional directives.
- Exact default status code, default path-preservation selection, URL joining/escaping and query merging semantics, Force SSL sequencing, applicable access/security controls and migration details remain OPEN where material.
- A redirect is a client-facing HTTP response, not server-side forwarding. Preserve standard status semantics and do not assert that clients always follow a redirect or preserve a method where the status does not require it.
- Detect obvious configuration-local loops where feasible; external redirect chains cannot be guaranteed loop-free by local validation.
- No new code, live configuration, release artifact or runtime tests have been produced.

#### Required verification

Qualify each approved status code, multiple source names, HTTP/HTTPS source behavior, configured target schemes, both path/query settings, applicable certificate and Force SSL behavior, malformed URL and conflict handling, and lifecycle operations. Inspect real HTTP responses and Location headers, not only generated configuration. Verify failed activation preserves working state, unrelated traffic and independent administration. Test legacy migration when approved and applicable platform/network modes. Record actual evidence.

### Q-024 — TCP/UDP Streams functionality

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Familiar TCP/UDP forwarding: configurable incoming port, TCP and/or UDP selection where supported, optional listener IP binding, destination hostname or IP and port, ordinary lifecycle controls and transparent application-protocol forwarding without mandatory TLS termination.
- B — Familiar forwarding with load balancing and failover: all of A plus optional multiple backend destinations, compatible native NGINX stream load-balancing algorithms and weights, primary/backup failover, connection/session timeouts and passive failure behavior.
- C — Custom Streams requirements.

Advice presented: B offers practical redundancy and distribution for TCP services and supported UDP workloads, without requiring a pool for ordinary forwarding or building a comprehensive Layer 4 orchestration platform. Use native NGINX Open Source stream functionality wherever possible. The illustrated SMTP primary/backup example was not an approved default or a guarantee of application-level availability.

#### Owner's verbatim answer

> Q-024 — My decision: Familiar forwarding with load balancing and failover

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-091 | NPMi MUST provide familiar standalone TCP and UDP stream forwarding, with a configurable incoming port, TCP and/or UDP selection where supported, optional local listener IP binding, destination hostname or IP address and destination port. Ordinary single-destination forwarding MUST NOT require creating a load-balancing pool or configuring TLS termination. | Create and exercise actual TCP and UDP forwarding, including distinct listener addresses, DNS/IP destinations and supported dual-protocol configurations; verify payload delivery and simple single-backend creation. |
| PRX-092 | Streams MUST support optional multiple-backend destinations, native NGINX Open Source stream load-balancing algorithms and configurable weights where compatible. The UI and API MUST expose only supported algorithm/protocol/parameter combinations and reject incompatible selections rather than silently ignore them. Exact algorithm coverage and defaults remain OPEN. | Use distinguishable backend fixtures and real TCP sessions and UDP traffic to verify distribution and weight effects; test invalid combinations and compare actual destination selection with the documented behavior. |
| PRX-093 | Streams MUST support practical primary/backup failover and compatible passive upstream failure detection. Behavior MUST reflect actual TCP/UDP protocol semantics; a successful socket connection or transmitted datagram MUST NOT be represented as proof of application health. | Induce failures and recoveries in primary and backup fixtures, test supported protocols and combinations, and observe new connection/session destinations and actual failure reporting. |
| PRX-094 | Streams MUST expose configurable connection/session timeouts and applicable native passive failure settings. Document and qualify protocol-specific timeout, failure, retry and recovery behavior without assuming HTTP semantics apply to Layer 4 traffic. | Test connection refusal, timeout, silent UDP backend and established-session interruption with controlled fixtures; verify actual timing, client behavior and backend selection. Exact fields, units, defaults and limits remain OPEN. |
| PRX-095 | Stream listeners MUST honor the approved host and bridge network modes, selectable local address bindings and IPv4/IPv6 capabilities. NPMi MUST accurately distinguish a configured stream, an active internal listener and an externally published/reachable listener. It MUST NOT report an unpublished bridge-mode port as externally available. | Inspect actual listeners and Docker publication, exercise permitted remote TCP/UDP connections and test conflicts, unavailable addresses and missing publication. The lifecycle mechanism for changing Docker mappings remains OPEN. |
| PRX-096 | Streams MUST support create, edit, enable, disable and delete operations through the approved immediate validated Save and Apply workflow. Invalid or failed activation MUST preserve or recover working configuration, protect unrelated traffic and maintain independent administration. | Exercise each lifecycle action with real traffic; inject conflicting ports, invalid backend settings, activation failures and concurrent changes; verify effective state, diagnostics and unaffected services. |
| PRX-097 | Stream load balancing and failover MUST remain optional, practical and integrated into the approved single NPMi container, common configuration engine and selective privilege architecture. Do not add an enterprise traffic orchestration system, an external controller, or mandatory extra service. Preserve supported legacy stream behavior and explicitly resolve incompatible migrations. | Review UI/API, dependencies, process/deployment inventory and migration mappings; demonstrate simple forwarding without advanced configuration and qualify migrated stream behavior when migration is approved. |

#### Scope, restrictions and operational implications

- Option B is approved, including the complete option A baseline. Preserve PRX-011, PRX-001–007, DEP-032–037, GOV-002 and all prior requirements.
- HTTP upstream health and error policies do not automatically extend to streams. Active stream checks, TLS termination, SNI-based routing, PROXY protocol and original-client-IP handling remain OPEN where material.
- A TCP stream normally forwards application bytes without interpreting them. Existing TCP sessions cannot generally be transferred transparently to a different backend on failure; UDP session/failure detection is protocol dependent. Do not promise application availability, transparent session migration, universal replay or identical behavior across protocols.
- Exact compatible algorithms, weight/backup combinations, timeout and passive failure defaults, stream listener publication, all-backends-unavailable behavior, application-specific health checks and migration details remain OPEN. Avoid unnecessary enterprise expansion or redundant operator controls.
- No implementation, production configuration, release artifact or runtime tests have been changed or produced.

#### Required verification

Use actual TCP and UDP client/backend fixtures to qualify single and multiple destinations, compatible distribution and weights, primary/backup selection, passive failure/recovery, configured timeouts, listener binding and external publication in applicable supported network modes. Distinguish new sessions from established connections and passive transport observations from application health. Exercise lifecycle operations, failure injection, independent administration and unrelated traffic. Record actual traffic and effective state; rendered NGINX configuration alone is insufficient. Qualify supported platform combinations and approved legacy migration.

### Q-025 — Active health checks for Streams

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Active TCP health checks with automatic failover and recovery: optional TCP connection probes, configurable interval, timeout and consecutive failure/recovery thresholds, automatic exclusion and reentry for eligible pooled backends, and single-destination monitoring. UDP retains qualified native passive behavior.
- B — Active TCP and protocol-specific UDP health checks: all of A plus meaningful UDP request/response probes.
- C — Passive stream health detection only.
- D — Custom stream health check requirements.

Advice presented: extend the approved first-party Go health-check capability to TCP connection probes, sharing the existing health-state and activation mechanisms where appropriate. A successful TCP connection establishes transport reachability, not application health. Reliable active UDP checks generally require protocol-specific request/response validation; avoid introducing a comprehensive monitoring system. Illustrated settings and backend addresses were examples, not approved defaults.

#### Owner's verbatim answer

> Q-025 — My decision: Active TCP health checks with automatic failover and recovery

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-098 | NPMi MUST provide optional active TCP connection health checks for TCP stream backends, including single-destination streams and individual members of multi-backend pools. Probes MUST run independently of incoming customer traffic and use the approved integrated first-party Go health-check capability within the single application container. | Observe scheduled TCP connection attempts with no customer traffic; verify individual backend results and single-destination monitoring; inspect actual runtime/deployment inventory for absence of additional required services. |
| PRX-099 | Active TCP checks MUST provide validated configuration for check interval, connection timeout and consecutive failure/recovery thresholds, with documented practical defaults. Exact defaults and permitted ranges remain OPEN. | Change each supported setting and observe actual probe timing and threshold transitions; reject invalid values and verify settings persist across restart/recreation. |
| PRX-100 | For TCP pools with active checks enabled, a backend meeting the approved failure threshold MUST automatically be excluded from new connections; an eligible backend meeting the recovery threshold MUST automatically return to routing eligibility, subject to configured enabled/disabled state and primary/backup role. No manual Apply action may be required. | Use distinguishable TCP backends, induce failure and recovery without customer-triggered detection, then establish new connections and verify actual destinations, primary/backup behavior and restoration. Verify disabled backends are not re-enabled. |
| PRX-101 | Health-driven stream routing changes MUST use the approved validated activation and recovery mechanism, with coordinated and bounded transitions resistant to flapping, stale results and concurrent operator edits. A successful probe MUST NOT be reported as successful routing recovery before activation is verified. | Inject rapid failures/recoveries, delayed probe results, simultaneous edits and failed activation; verify bounded changes, last known-good preservation, effective destinations and truthful management status. |
| PRX-102 | TCP health status MUST distinguish successful transport connection, failed or timed-out connection, unknown/stale monitoring state, administrative disablement and effective routing eligibility. It MUST NOT imply that a successful TCP connection establishes application-level health or that a single destination has an alternate backend. | Test a TCP listener whose application is not functioning, connection refusal, timeout, interrupted monitoring, disabled backends and a failed single-destination stream; compare reported status with observed transport and routing behavior. |
| PRX-103 | UDP streams MUST retain qualified native passive failure and failover behavior. Active UDP protocol-specific probes are outside this approved scope and MUST NOT be introduced without explicit owner approval. NPMi MUST NOT report UDP application health from mere datagram transmission or claim the same failure guarantees as TCP. | Exercise real UDP forwarding and supported passive failure cases; review UI/API and diagnostics for accurate protocol distinctions and absence of unapproved active UDP probe controls. |
| PRX-104 | Active TCP monitoring and recovery MUST preserve independent administration, unrelated proxy and stream traffic, operator-defined configuration, selective privileges and the approved single-container architecture. Reuse the common health-check architecture rather than creating a separately deployed monitoring or orchestration system. | Induce monitoring failure, TCP backend failure and failed configuration activation while exercising unrelated healthy services and Admin; inspect runtime/dependency inventory and configuration persistence. |
| PRX-105 | NPMi MUST document and qualify actual new-connection behavior when no eligible TCP stream backend remains, including automatic recovery. It MUST NOT apply the HTTP 503 page policy to arbitrary Layer 4 traffic, claim successful failover with no eligible backend, or promise transparent transfer of established TCP sessions. Exact client-visible failure handling remains OPEN. | Fail all backends and observe actual connection behavior, health status and recovery after a backend qualifies; test established-session interruption separately; verify unrelated services remain operational. |

#### Scope, restrictions and operational implications

- Option A is approved. B and C are not approved. Preserve the practical stream forwarding, balancing and passive failure requirements PRX-091–097 and the approved HTTP health-check requirements PRX-037–053.
- Active TCP checks are transport-level connection probes, not application-specific request scripts, TLS certificate verification probes, SMTP/DNS protocol monitoring, or a general-purpose monitoring platform. Additional probe types require approval.
- The approved automatic exclusion and recovery policy concerns new connections; established sessions may fail when a backend fails, and cannot generally be migrated transparently.
- Exact default intervals/timeouts/thresholds, initial unknown/stale state handling, activation implementation and all-backends-unavailable behavior remain OPEN where material. Keep the operator-facing configuration simple under GOV-002.
- UDP passive detection is not equivalent to TCP connection checks. No active UDP probes or new protocol-specific monitoring dependencies are authorized.
- TLS termination, SNI-based routing, PROXY protocol, original client IP handling and stream-specific security controls remain separate decisions. No specific NGINX module or extra runtime privilege is approved.
- No application code, live node, deployment, release image or runtime tests have been changed or produced by recording this decision.

#### Required verification

Qualify real scheduled TCP connection checks with no customer traffic, configurable timing and thresholds, failure/recovery transitions, automatic exclusion and reentry using new TCP sessions, primary/backup semantics, single-destination monitoring, disabled members, stale results, flapping and activation failures. Verify accurate transport-level status, unchanged unrelated traffic and independent Admin operation. Exercise all-backends-unavailable behavior once specified and record limitations for established sessions. Test UDP passive behavior separately without claiming active UDP coverage. Record actual traffic, probe, configuration and process evidence across applicable supported platform/network modes.

### Q-026 — Stream TLS passthrough and SNI routing

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Traditional stream forwarding and TLS passthrough; no native SNI-based stream routing or stream TLS termination.
- B — Traditional forwarding with optional SNI-based routing: route compatible encrypted TCP connections by visible client-supplied SNI on a shared listener to a configured destination or compatible backend pool, without terminating or decrypting TLS. Provide simple hostname mappings and explicit unmatched/no-SNI behavior.
- C — Custom TLS stream routing requirements.

Advice presented: B provides useful shared-IP/port routing for compatible TLS services while retaining backend-owned certificates and native NGINX Open Source stream processing. The NGINX ssl_preread module is a candidate native capability requiring actual build/runtime qualification. Visible SNI is routing metadata, not authentication. Plaintext protocols, STARTTLS negotiation, arbitrary UDP traffic and encrypted ClientHello cannot be assumed to expose a usable routing hostname. The illustrated mail services and port numbers were examples, not approved defaults.

#### Owner's verbatim answer

> Q-026 — My decision: Traditional forwarding with optional SNI-based routing

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-106 | Preserve traditional TCP/UDP stream forwarding and ordinary TCP TLS passthrough. SNI routing MUST be optional and MUST NOT be required for single-destination streams, conventional port-based pools or non-TLS traffic. | Exercise existing plain TCP, UDP and encrypted TCP forwarding with SNI routing disabled; verify payload delivery and unchanged backend TLS termination. |
| PRX-107 | NPMi MUST support optional hostname-based routing of compatible TLS TCP connections sharing a listener using visible SNI supplied in the TLS ClientHello. Administrators MUST be able to configure straightforward hostname-to-destination mappings, including compatible backend pools. | Configure distinct TLS backends on one listener and issue real TLS connections with different visible SNI names; verify actual destinations and backend certificate identities. |
| PRX-108 | SNI-based passthrough MUST NOT terminate or decrypt client TLS at NPMi. Backend certificate ownership, private keys and end-to-end TLS negotiation MUST remain at the selected backend for this mode. The routing hostname MUST NOT be treated as proof of identity or authorization. | Verify the selected backend completes TLS negotiation and presents its own certificate; demonstrate that NPMi requires no backend private key for passthrough. Test untrusted and mismatched SNI inputs against approved access controls. |
| PRX-109 | The SNI-routing configuration MUST provide explicit, predictable unmatched/no-SNI handling and validate ambiguous hostname mappings, listener conflicts and unsupported combinations. Do not silently send a connection to an arbitrary backend. Exact matching and fallback choices remain OPEN. | Test matching and nonmatching visible hostnames, absent SNI, malformed or unsupported ClientHello and conflicting listener/mapping configuration; verify the subsequently specified fallback behavior and preservation of working configuration. |
| PRX-110 | SNI routing MUST use qualified NGINX Open Source capabilities and remain within the approved single-container, common configuration engine and practical-simplicity architecture. Required module availability MUST be verified on all approved release architectures. No NGINX Plus requirement, separate TLS inspection service or generalized conditional routing engine is authorized. | Inspect actual NGINX build/module configuration and runtime dependencies; qualify SNI routing on each supported platform combination and exercise normal forwarding without extra services. |
| PRX-111 | Applicable stream backend pools MUST retain approved load balancing, passive failure detection and optional active TCP health checks when used with SNI routing. Health-driven changes and operator changes MUST preserve independent administration and unrelated services and use approved validated activation and recovery. | Exercise distinct SNI routes with compatible multi-backend pools, backend failure and recovery, conflicting edits and failed activation. Verify actual new-session destinations, accurate health status and unrelated service continuity. |
| PRX-112 | Management and documentation MUST accurately describe SNI visibility and protocol limitations. Do not claim universal hostname detection for arbitrary TCP, UDP, plaintext negotiation, STARTTLS or hostnames hidden by encrypted ClientHello. Do not equate passthrough routing with HTTP reverse proxy routing or TLS termination. | Test supported TLS clients plus representative no-visible-SNI cases and ordinary streams; review UI/status/documentation for accurate capability reporting and approved fallback handling. |

#### Scope, restrictions and operational implications

- Option B is approved; preserve PRX-091–105 and prior requirements. SNI routing is additive and optional, not a replacement for existing Streams or HTTP Proxy Hosts.
- SNI is visible client-supplied metadata when available, not proof of authorization. Do not bypass access policy or certificate identity verification based solely on a supplied hostname.
- Exact hostname matching, wildcard support, fallback selection, listener ownership and collision behavior with HTTP/HTTPS listeners, pool integration and implementation details remain OPEN where material. Keep the operator interface straightforward under GOV-002.
- The NGINX SSL Preread module is a technical reference, not evidence that any particular shipped binary includes it: https://nginx.org/en/docs/stream/ngx_stream_ssl_preread_module.html
- Stream TLS termination, upstream TLS origination, PROXY protocol, and source-address preservation mechanisms remain separate decisions. This answer does not authorize TLS interception, arbitrary protocol inspection or additional host privileges.
- No application code, module build, runtime test, live node, deployment or release artifact has been changed or produced.

#### Required verification

Exercise ordinary TCP, UDP and TLS passthrough streams, then multiple visible SNI names on one listener using real TLS clients and distinct backend certificates. Verify the selected destinations, backend-owned TLS negotiation, unmatched/no-SNI and unsupported-input handling once specified, listener conflicts, compatible pools, health-driven failure/recovery and preservation of unrelated traffic and independent administration. Test failed activation and recovery, actual NGINX module availability and the supported platform/network matrix. Record real runtime evidence rather than treating generated directives or a build flag as proof of functionality.

### Q-027 — Stream client IP forwarding (PROXY protocol)

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Traditional stream forwarding only; no inbound or outbound PROXY protocol.
- B — Optional outbound PROXY protocol for compatible TCP backends, disabled by default and explicitly enabled for applicable streams or SNI destinations according to qualified native NGINX capabilities.
- C — Optional inbound and outbound PROXY protocol, with dedicated trusted inbound listener configurations and additional source-trust requirements.
- D — Custom client IP forwarding requirements.

Advice presented: B provides useful original-client connection metadata for compatible backend logging and access controls without introducing an inbound source-trust boundary or transparent-routing architecture. The backend must explicitly understand the PROXY protocol header; incompatible applications may reject or misinterpret the connection. Use native NGINX Open Source functionality rather than implement another protocol handler. The illustrated addresses were examples, not approved defaults.

#### Owner's verbatim answer

> Q-027 — My decision: Optional outbound PROXY protocol

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-113 | NPMi MUST support optional outbound PROXY protocol for compatible TCP stream backends using qualified native NGINX Open Source capabilities. It MUST be disabled by default and require explicit configuration. | Create a default stream and verify that no PROXY header is injected; explicitly enable the feature and verify that a compatible backend parses actual forwarded connection metadata. |
| PRX-114 | Outbound PROXY protocol MUST have a straightforward control in applicable stream configuration. Applicable SNI destinations and backend pools MUST support the feature where the selected NGINX configuration can enforce it correctly. Incompatible combinations MUST be rejected or explicitly reported rather than silently ignored. Exact configuration granularity remains OPEN where native capability imposes constraints. | Exercise ordinary streams, compatible pools and SNI routes with the feature enabled and disabled; test mixed or incompatible backend configurations and verify actual wire behavior. Resolve any material limitations with the owner. |
| PRX-115 | Forwarded metadata MUST reflect trustworthy connection information actually available to NPMi. The application MUST distinguish the transport peer address from reported original-client metadata and MUST NOT invent an original address when Docker, NAT or another intermediary obscures it. | Capture real backend connections in applicable host and bridge configurations using IPv4 and IPv6; compare forwarded source/destination metadata against observed connection details and document limitations. |
| PRX-116 | The management interface and documentation MUST explicitly warn that backend support is required and that enabling PROXY protocol against an incompatible backend can break connections. Supported wire versions and native NGINX build/module capabilities MUST be documented and qualified; no unverified protocol version or UDP support may be advertised. | Test compatible and incompatible backend fixtures, inspect actual header bytes and the shipped NGINX build, and verify operator-facing descriptions match runtime behavior. |
| PRX-117 | Preserve approved TCP TLS passthrough and SNI routing when using compatible PROXY-aware TLS backends. NPMi MUST NOT terminate or decrypt TLS merely to forward connection metadata. | Connect with real TLS clients to a backend that parses PROXY metadata before TLS negotiation; verify selected backend, original metadata, backend certificate presentation and successful encrypted traffic. |
| PRX-118 | Preserve approved stream pooling, passive failure detection and optional active TCP connection checks. Health status MUST remain truthful about transport reachability, including where a backend requires PROXY headers for application traffic; do not treat a bare successful TCP connection as proof of PROXY compatibility. | Exercise enabled pools, active checks, failover, recovery and incompatible backend behavior; verify actual new-session routing and reported health semantics. |
| PRX-119 | Inbound PROXY protocol interpretation, transparent source-address spoofing, additional host routing changes or elevated privileges MUST NOT be introduced by this decision. Ordinary incoming TCP traffic MUST NOT gain trusted original-client identity merely by supplying a PROXY-like header. | Review effective listeners, privileges and configuration; submit crafted incoming metadata and verify NPMi does not treat it as trusted source identity. Document that an ordinary stream may transparently relay application bytes without interpreting them. |
| PRX-120 | Outbound PROXY protocol changes MUST use immediate validated Save and Apply, preserve known-good configuration on failure, and remain integrated with the single-container, shared-codebase and practical-simplicity architecture. | Exercise enable/disable changes, invalid combinations, activation failure and recovery; verify unrelated streams, HTTP proxy traffic and independent Admin access remain functional. Inspect runtime inventory for unapproved services or dependencies. |

#### Scope, restrictions and operational implications

- Option B is approved. Inbound PROXY interpretation from option C is not approved; traditional forwarding remains the default. Preserve PRX-091–112 and previous requirements.
- PROXY protocol conveys connection metadata; it does not change the actual upstream TCP peer address. Trusting the forwarded metadata is a backend deployment responsibility; document the need for the backend to restrict trusted PROXY senders appropriately.
- NGINX outbound PROXY support and version/configuration granularity must be qualified against the actual shipped NGINX Open Source build. Do not imply that different SNI destinations on the same native listener can always independently choose incompatible header settings.
- Exact supported outbound wire version, listener versus destination configuration granularity, IPv4/IPv6 metadata behavior, compatibility with SNI maps and pools, and migration mappings remain OPEN where material. UDP PROXY support, inbound PROXY interpretation, transparent proxy routing and arbitrary protocol-specific metadata extensions are not approved.
- The technical reference is https://docs.nginx.com/nginx/admin-guide/load-balancer/using-proxy-protocol/ ; actual module/version and runtime support must be established during qualification.
- No application code, deployment, production configuration, release artifact or runtime test has been changed or produced.

#### Required verification

Use actual TCP clients and PROXY-aware backend fixtures to inspect transmitted wire headers, source/destination metadata, default-disabled behavior, IPv4/IPv6 and compatible network modes. Exercise PROXY-aware TLS passthrough, applicable SNI routes and pools, active TCP health checks, failover and recovery. Test incompatible destinations, forged inbound metadata, configuration conflicts and failed activation; verify truthful status, known-good preservation, unrelated traffic and independent administration. Qualify the actual shipped NGINX capabilities on all approved architectures. Document limitations and resolve material conflicts with the owner before implementation or release qualification.

### Q-028 — TLS termination for Streams

Date: 2026-11-29
Status: APPROVED — explicit owner answer establishes option B (incoming TLS termination and forwarding to a non-TLS backend).
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Traditional forwarding and TLS passthrough only.
- B — Optional stream TLS termination using NPMi-managed certificates and forwarding plaintext TCP application traffic to a configured backend.
- C — Optional stream TLS termination and backend re-encryption with backend identity verification.
- D — Custom stream TLS requirements.

Advice presented: preserve passthrough and consider termination if there is a concrete need to manage certificates in front of non-TLS services. The owner clarified that TLS termination in front of a non-TLS service is expected functionality, not an exceptional use case.

#### Owner's verbatim answer

> Some of this is common sense. Yes, if the service offers SSL in front of a non-ssl service, npmi is the termination.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| PRX-121 | NPMi MUST support optional incoming TLS termination for compatible TCP streams that offer TLS in front of a non-TLS backend. NPMi MUST present the selected certificate, terminate incoming TLS and forward the decrypted application bytes to the configured plaintext destination. | Connect to a TLS-enabled stream backed by a plaintext TCP fixture; verify the presented certificate, TLS negotiation and correct application byte delivery over the backend connection. |
| PRX-122 | Stream TLS termination MUST integrate with the shared NPMi certificate management and lifecycle capabilities, subject to the later approved certificate requirements. Certificate selection and renewal MUST NOT require an additional permanent container or separate operator-managed certificate system. | Select a managed certificate, exercise actual TLS negotiation, replace or renew the certificate according to its approved lifecycle and verify the new certificate is served without unrelated service disruption. |
| PRX-123 | Ordinary TCP/UDP forwarding, TLS passthrough and optional SNI-based passthrough routing MUST remain supported. Termination MUST be a deliberate configuration choice, not inferred from a port number, and the interface MUST clearly distinguish encrypted client transport from plaintext backend transport. | Exercise each approved mode and inspect actual traffic on both legs; verify unencrypted forwarding and passthrough remain unchanged, and no port number alone triggers decryption. |
| PRX-124 | Terminated streams MUST retain compatible approved pooling, passive failover, active TCP monitoring and optional outbound PROXY protocol. Unsupported combinations MUST be identified and rejected rather than silently changing transport or security behavior. | Test applicable termination with real backend pools, recovery and PROXY-aware plaintext backends; exercise incompatible combinations and inspect actual traffic and health reporting. |
| PRX-125 | Stream TLS termination MUST use qualified native NGINX Open Source functionality, protect certificate private keys and use the existing immediate validated activation and recovery workflow. Failed configuration or certificate activation MUST preserve known-good state, independent administration and unrelated traffic. | Qualify the actual shipped stream TLS module across supported architectures; exercise invalid certificates, key access, listener conflicts and activation failures, verifying actual TLS behavior and unrelated services. |

#### Scope, restrictions and operational implications

- The owner's explicit answer approves incoming TLS termination in front of a non-TLS service (option B). Separate upstream TLS origination/re-encryption from option C is not implied by this answer. Preserve the previously approved passthrough, SNI, health-check and outbound PROXY functionality.
- Application-specific STARTTLS negotiation, mutual TLS, arbitrary TLS interception and stream-level upstream re-encryption are not approved by this decision.
- Exact certificate selection controls, applicable protocol/version policy, listener/SNI combinations, renewal activation details and qualified native module behavior remain subject to later certificate and implementation qualification decisions.
- The owner's feedback that some questions concern common-sense functionality is recorded. Continue explicit approval for material scope, product behavior and security tradeoffs; group closely related routine requirements where possible rather than asking separate questions for ordinary consequences of already-approved functionality. This does not waive GOV-001 or authorize unapproved features.
- No application code, production configuration, release artifact or runtime test has been changed.

#### Required verification

Use actual TLS clients and plaintext TCP backends to verify the termination boundary, selected certificate and application traffic. Exercise ordinary forwarding, passthrough and compatible pooling, failover, health checks and outbound PROXY support. Verify certificate lifecycle integration, valid activation, protection of keys, failure recovery and independent Admin availability. Qualify real shipped modules and supported platforms. Do not claim arbitrary STARTTLS or upstream re-encryption support.

### Q-029 — Certificate management scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Familiar certificate management: Let's Encrypt HTTP-01 and DNS-01 issuance, wildcard and multi-domain certificates, supported DNS provider integrations, imported custom certificates and private keys, automatic and manual renewal, replacement, expiration and renewal status, reusable certificates, automatic activation after successful renewal and secure credential/key storage.
- B — All of A plus configurable additional ACME authorities, custom ACME directory endpoints and External Account Binding where supported.
- C — Custom certificate management requirements.

Advice presented: B is useful for alternative or private ACME authorities; A is sufficient for ordinary Let's Encrypt and imported-certificate deployments. The owner selected A. Reuse one lifecycle mechanism across compatible listeners rather than introduce separate certificate managers.

#### Owner's verbatim answer

> Q-029 — My decision: Familiar certificate management

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| CERT-001 | NPMi MUST provide integrated Let's Encrypt ACME issuance using HTTP-01 and DNS-01 validation, including multi-domain certificates and wildcard names through DNS-01. The ordinary issuance workflow MUST NOT require an external operator-managed certificate client or separate permanent container. | Issue real certificates using authorized Let's Encrypt test infrastructure, including HTTP-01, DNS-01, multiple SANs and wildcard DNS-01. Verify actual certificate contents and installed listener behavior. |
| CERT-002 | DNS-01 MUST support qualified DNS-provider integrations with validated provider-specific configuration, protected credentials, useful diagnostics, propagation-aware validation and cleanup of challenge records created by NPMi. The provider inventory is OPEN in Q-030. | Issue through each subsequently approved provider using authorized DNS zones, exercise missing permissions, propagation delays, failed validation and cleanup without deleting unrelated TXT records. |
| CERT-003 | NPMi MUST permit importing custom certificates, certificate chains and matching private keys. Validate parseability, key correspondence, applicable validity and hostname coverage, and provide actionable diagnostics without exposing private keys. Do not silently replace a working certificate with invalid material. | Import representative valid and invalid chains/keys, mismatched pairs, expired certificates and names; verify intended import/assignment behavior, diagnostics and actual TLS presentation. Exact accepted formats and exceptional-certificate policy remain OPEN where material. |
| CERT-004 | Certificates MUST be reusable across applicable HTTP proxy hosts, Redirection Hosts, management HTTPS and terminated TCP streams, subject to their approved listener and trust requirements. Preserve existing bootstrap management TLS and backend-owned passthrough behavior. | Assign the same compatible certificate to multiple listeners, verify actual TLS handshakes, and confirm ordinary passthrough remains backend-terminated. Verify invalid references and incompatible assignments are rejected or explicitly diagnosed. |
| CERT-005 | NPMi MUST automatically renew eligible Let's Encrypt-managed certificates, permit explicit manual renewal, and support replacement of imported certificates. Renewal MUST use the applicable authorized challenge mechanism, respect issuer limits and provide bounded retries and actionable failure information. Imported certificates MUST NOT be represented as automatically renewable without an approved issuance mechanism. | Exercise automated renewal with authorized test infrastructure, manual renewal, repeated failure and retry behavior, and imported certificate replacement; observe actual certificates and status. Exact schedule, retry defaults and manual renewal limits remain OPEN. |
| CERT-006 | Successfully issued or renewed certificate material MUST be safely activated on compatible referencing listeners without requiring individual manual reconfiguration. Failed issuance, validation, deployment or activation MUST preserve or recover known-good material and working configuration; the management interface MUST distinguish issuance from successful serving. | Renew or replace a shared certificate, inspect the served serial/fingerprint on referencing listeners, inject failed activation and confirm known-good preservation, independent administration and unrelated traffic continuity. |
| CERT-007 | The certificate interface MUST provide accurate certificate source, covered names, validity/expiration, renewal eligibility and renewal/activation status, with actionable errors. Administrators MUST be able to manage certificate lifecycle and see references before deleting certificate material. Referenced-certificate deletion MUST NOT silently break working TLS. | Compare displayed information with actual certificate metadata and served material; exercise successful and failed renewal, nonrenewable imports, referenced deletion, authorization and restart/recreation. Exact intentional removal workflow remains OPEN. |
| CERT-008 | Private keys, ACME account material and DNS credentials MUST be protected by the approved selective privilege, unified persistence and security architecture. Unauthorized users MUST NOT obtain secrets through ordinary readback, logs or diagnostics. Backup, restore and migration MUST preserve authorized certificate material and references according to their subsequently approved contracts. | Exercise unauthorized API/UI access, inspect permissions and diagnostics, restart/recreate using supported persistence modes, and qualify approved backup/restore and legacy migration. Exact secret-storage mechanism and export permissions remain OPEN. |
| CERT-009 | Certificate management MUST remain familiar and practical under GOV-002, integrated with the approved single-container and first-party supervision/configuration architecture. No additional configurable ACME authorities, arbitrary ACME directory URLs, External Account Binding, internal CA service or enterprise PKI platform is authorized by this decision. | Review management scope and runtime inventory; qualify actual Let's Encrypt issuance and imported-certificate handling without unapproved services or issuer configuration. |

#### Scope, restrictions and operational implications

- Option A is approved. Option B is not approved. A custom certificate imported from another issuer is not equivalent to native automated issuance against that issuer.
- Routine validation, safe persistence, listener assignment, renewal activation and useful status are included in the approved certificate lifecycle; they need not be posed as independent feature decisions.
- HTTP-01 requires appropriate public challenge reachability and DNS-01 requires the appropriate DNS control and propagation. Do not imply wildcard HTTP-01 issuance or universal issuance behind inaccessible listeners. Test infrastructure is for qualification, not an additional supported production issuer.
- Exact DNS provider inventory, ACME client dependency or native implementation choice, challenge listener integration, credential configuration, renewal/retry defaults, key algorithms and formats, TLS policy, export authorization and migration mappings remain OPEN where material. No particular third-party library or provider API is approved.
- No application code, certificate order, DNS modification, production deployment, release artifact or runtime test has been changed or performed.

#### Required verification

Qualify actual Let's Encrypt issuance and renewal using authorized testing infrastructure, HTTP-01 reachability, DNS-01 and wildcard challenges, multi-domain certificates, imports and key/chain validation. Exercise approved DNS providers, credential authorization, cleanup, persistence, referenced certificate deletion, expiration reporting and actual certificate presentation on applicable HTTP, management and terminated TCP listeners. Inject issuance and activation failures and verify last known-good preservation and unrelated traffic. Qualify applicable supported platforms and approved migration/backup contracts. Record real issuance, challenge and TLS evidence; a generated configuration or successful ACME order alone does not establish successful activation.

### Q-030 — DNS-01 provider coverage

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Curated DNS provider coverage: Cloudflare, Amazon Route 53, DigitalOcean, Google Cloud DNS, Azure DNS, Hetzner DNS, OVHcloud, deSEC, DuckDNS, Hurricane Electric DNS and RFC 2136, subject to actual provider API compatibility and qualification.
- B — Broad familiar DNS provider compatibility: all practically supportable DNS-01 integrations from a selected maintained ACME provider ecosystem, including the providers in A where supported, preserving familiar NPM/NPMi coverage where feasible.
- C — Custom DNS provider requirements.

Advice presented: use a maintained provider ecosystem rather than independently engineering every provider integration. Broad coverage reduces unnecessary restrictions and improves migration compatibility. Upstream availability does not establish NPMi runtime compatibility; every advertised integration must be qualified. No particular ACME library was selected.

#### Owner's verbatim answer

> Q-030 — My decision: Broad familiar DNS provider compatibility

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| CERT-010 | NPMi MUST pursue broad, familiar DNS-01 provider coverage using a maintained ACME provider ecosystem, rather than restrict support to a short curated list. The inventory MUST include the providers presented in option A where practically supported and assess the existing NPM/NPMi provider inventory for migration compatibility. | Produce an explicit provider-by-provider inventory comparing existing coverage, candidate ecosystem support, actual qualification and migration mapping. Identify limitations and resolve material omissions with the owner. |
| CERT-011 | NPMi MUST use a common provider configuration and lifecycle framework, with provider-specific credential fields, validation and actionable diagnostics. Ordinary DNS-01 issuance MUST NOT require manually scripting provider API requests or installing separate permanent services. | Exercise configuration, credential validation, issuance, renewal and error reporting across representative providers using the same certificate-management workflow; inspect runtime inventory. |
| CERT-012 | Each advertised provider integration MUST be qualified against its actual supported API and selected ACME ecosystem implementation. An upstream plugin listing, successful build, mocked request or shared interface alone MUST NOT be presented as proof of live provider compatibility. | Record version/API evidence and actual authorized challenge creation, propagation, successful validation and cleanup for each advertised provider, including failure and credential-permission scenarios. |
| CERT-013 | Provider integrations MUST comply with CERT-002 and CERT-008 for least-privilege credentials where supported, protected storage, secret redaction, challenge cleanup and isolation of unrelated DNS records. Provider credentials MUST NOT be exposed through ordinary configuration readback or diagnostics. | Test authorized DNS zones and narrowly scoped credentials, failed challenge and cleanup scenarios, preservation of unrelated TXT records, unauthorized UI/API reads and secret handling. |
| CERT-014 | Supported legacy DNS-01 provider settings and certificate references MUST be migrated under the approved migration contract. Unsupported, changed or unqualified providers and incompatible credential mappings MUST be explicitly identified rather than silently omitted, guessed or advertised as working. | Qualify representative legacy mappings and renewal after migration; produce an explicit exception register for providers requiring owner resolution. |
| CERT-015 | Broad compatibility MUST remain maintainable under GOV-002 and the single-container, shared-codebase architecture. Select an appropriate maintained ecosystem after comparing actual coverage, security, maintenance, platform compatibility and operational cost. No arbitrary executable DNS hooks, independent provider microservices or unapproved ACME client dependency are authorized. | Review the candidate comparison and approved dependency decision; inspect provider configuration, dependency inventory, supported architectures and ongoing qualification evidence. |

#### Scope, restrictions and operational implications

- Option B is approved; the restricted curated-only approach is not approved. CERT-001–009 remain binding, including Let's Encrypt as the supported automated issuer. Broad DNS coverage does not authorize additional ACME authorities.
- The option A provider names are candidate requirements subject to actual provider/API support, not verified integrations. Current provider inventories, renamed/discontinued APIs, ecosystem coverage, credential fields and platform support have not been verified during this requirements decision.
- The exact provider inventory, maintained ACME ecosystem and dependency versions, native versus bundled implementation, qualification credential/access arrangements and provider-specific migration mappings remain OPEN. Material omissions or qualification blockers require explicit owner resolution rather than an undocumented reduction in scope.
- Live provider qualification depends on authorized test zones and credentials for the applicable providers; those resources have not been established for every provider. Do not claim full live qualification without evidence or replace live qualification with mocks.
- DNS-01 certificate validation is distinct from Dynamic DNS A/AAAA address updates; this decision does not approve a Dynamic DNS feature or its provider inventory.
- No code, DNS records, certificate orders, credentials, deployment, release artifact or runtime tests have been changed.

#### Required verification

Establish the explicit current provider inventory and compare legacy compatibility and maintained ecosystem candidates before selecting dependencies. Qualify each advertised integration using authorized provider-specific DNS resources and real ACME testing, including credential permissions, challenge creation/propagation/validation/cleanup, renewal, failure recovery, protection of unrelated records and secret redaction. Record actual results and unqualified providers separately; resolve blockers with the owner. Verify integration with shared certificate lifecycle, approved migration and supported platform requirements. No provider is marked verified by this documentation decision.

### Q-031 — Firewall management scope and deployment modes

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B, with three required deployment topologies.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Application-level security only; external host firewall management remains the operator's responsibility.
- B — Integrated firewall with managed and unmanaged deployment modes, including IPv4/IPv6, listener-aware TCP/UDP ingress controls, authorized rule ownership, management protection, validated changes, coexistence, safe relinquishment and recovery within the single-container selective-privilege architecture.
- C — Custom firewall requirements.

Advice presented: retain integrated firewall functionality while permitting operators to retain external firewall control. A rule in a container network namespace does not necessarily protect the Docker host. The enforcement boundary and privilege mechanism must match actual packet paths and be qualified, rather than inferred from the presence of a firewall configuration.

#### Owner's verbatim answer

> Q-031 — My decision: Integrated firewall with managed and unmanaged deployment modes
> Additional binding requirements: Realistically there are three ways npmi will be deployed.
>
> 1.) Container directly connected to the internet (public ip address).
> 2.) Docker host directly connected to the internet (public ip address).
> 3.) Behind hardware firewall/router with forwarded ports pointed npmi.
>
> Unless there is something i'm not considering.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-001 | NPMi MUST support integrated firewall management and an explicitly selectable unmanaged mode. Unmanaged mode MUST leave external firewall control with the operator and MUST NOT imply NPMi host-level enforcement. Approved application-layer restrictions MUST remain effective in either mode. | Exercise equivalent proxy and Admin configurations in managed and unmanaged modes; inspect actual rule ownership, network behavior and accurate status. |
| FW-002 | NPMi MUST support the owner-specified topology of a container with its own directly Internet-reachable public IP address. Enforcement MUST protect actual traffic to that container's addresses and listeners at an appropriate authorized boundary; it MUST NOT be assumed that the Docker host's ordinary INPUT rules see such traffic. | Qualify a directly addressed container network with actual externally originated IPv4/IPv6 traffic where supported. Exercise permitted and blocked TCP/UDP ingress and management restrictions; inspect actual packet traversal and rule counters. Exact network driver support and privilege requirements remain OPEN. |
| FW-003 | NPMi MUST support the owner-specified topology of a directly Internet-reachable Docker host with public IP addresses. Preserve approved host networking and bridge-mode published-port deployments subject to their actual capabilities. In managed mode, enforce the authorized NPMi traffic scope at the actual ingress path, including applicable forwarding paths, without claiming protection of unrelated host services. | Qualify host networking and bridge/published-port traffic from external clients, including applicable IPv4/IPv6 paths, permitted and denied sources and ports, and continued operation of unrelated host/container services. |
| FW-004 | NPMi MUST support the owner-specified topology behind an external hardware firewall/router with forwarded ports directed to NPMi. Managed local enforcement and unmanaged operation MUST coexist with operator-managed upstream filtering and forwarding. NPMi MUST NOT require or assume control of the upstream router. | Test actual traffic through an upstream firewall/NAT fixture, including forwarded TCP/UDP, restricted management access, source-address visibility and intentionally unforwarded ports; verify NPMi does not falsely report external reachability or upstream rule enforcement. |
| FW-005 | Deployment topology, Docker networking mode and firewall management mode MUST be represented as separate concerns. Public IP ownership, NAT, forwarded ports and directly routed addresses MUST NOT be conflated with whether NPMi is authorized to manage rules. The chosen enforcement scope and any unsupported or unqualified combination MUST be visible and truthful. | Exercise the three topologies with applicable managed/unmanaged and host/bridge/direct-address configurations; verify settings and observed enforcement boundaries. Explicitly resolve unsupported combinations with the owner rather than silently downgrade security. |
| FW-006 | Managed firewall functionality MUST support listener-aware TCP/UDP ingress rules for IPv4 and IPv6 where supported, operator-defined permitted sources, and management-access protection consistent with approved DEP-038–043. Firewall policy MUST distinguish application traffic from Admin and unrelated host services. | Exercise allowed and denied sources and listeners using real IPv4/IPv6 TCP/UDP clients, including management access, listener changes and source-address limitations. |
| FW-007 | NPMi MUST manage only its explicitly authorized firewall rule scope, preserve unrelated host and Docker networking rules, and perform validated changes with lockout prevention, recoverable failures and safe relinquishment of management. | Populate representative unrelated host and Docker rules, change NPMi listeners and firewall policies, inject failures, exercise recovery and transitions to/from unmanaged mode, and verify unrelated rules and traffic remain intact. |
| FW-008 | Integrated firewall enforcement MUST stay within the one self-contained application container and approved selective-privilege architecture. No mandatory firewall companion, permanent separate agent, unrestricted privileged container or unrestricted Docker socket is authorized. Required permissions and packet-path reachability MUST be qualified rather than inferred. | Inspect actual process, container, capability and namespace configuration; verify enforcement at the intended boundary and rejection/reporting when required access is unavailable. Resolve any conflict with deployment/platform requirements before implementation or qualification. |
| FW-009 | Management and documentation MUST accurately distinguish configured rules, effective local enforcement, upstream filtering and observed external reachability. NPMi MUST NOT claim a host or container is protected merely because a rule exists in the wrong namespace or because a port is listed as configured. | Compare UI/API status and diagnostics with actual external traffic, local rules and counters, missing privileges, bridge publication, upstream forwarding and failure scenarios. |

#### Scope, restrictions and operational implications

- Option B and all three owner-specified deployment topologies are approved. Preserve GOV-002, LOCK-001, DEP-001–005, DEP-032–055 and all previously approved security and networking requirements.
- These three topologies describe where the Internet-facing address resides or how inbound traffic reaches NPMi. They are independent of the managed/unmanaged choice. A directly addressed container and a public Docker host have different enforcement boundaries; a behind-router deployment may use either container or host addressing internally.
- Additional ordinary variations to consider during qualification (advice only, not new owner-approved deployment categories): routed IPv6 or routed public IPv4 behind a firewall without NAT/port translation; private/LAN-only services without public ingress; and deployments behind cloud security groups, an external load balancer or another proxy. These are primarily variations of upstream filtering and routing, not a proposal to manage routers, cloud firewalls or load balancers. Routed IPv6 must be addressed consistently with already approved IPv6 support rather than assumed to be NAT-based. Existing internal-management use cases remain supported.
- Do not infer approval of a particular Docker direct-address driver, nftables/iptables backend, namespace access technique, kernel capability, Docker daemon modification, host-wide default-deny policy, upstream router integration or external management agent. The actual enforcement policy is OPEN in Q-032; implementation and platform limitations remain subject to qualification and explicit resolution.
- No application code, firewall rules, host networking, production deployment, release artifact or runtime tests have been changed.

#### Required verification

Build a topology-by-network-mode-by-management-mode qualification matrix, accounting for actual address ownership and packet traversal. Use real externally originated permitted and denied IPv4/IPv6 TCP/UDP traffic, Admin access, listener changes, forwarded ports, direct addressing and applicable routed traffic. Confirm actual enforcement boundary, rule ownership, coexistence with unrelated host/container services, recovery after failures, safe transition to unmanaged mode and honest status. Qualify required permissions and supported environments within the single-container architecture. Do not substitute syntax checks or container-local rule listings for demonstrated ingress enforcement.

### Q-032 — Managed firewall enforcement boundary

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — NPMi-scoped firewall management only: protect NPMi-controlled ingress in all three approved deployment topologies and preserve unrelated host/container traffic.
- B — NPMi-scoped firewall with optional full host firewall management: all of A plus an explicitly enabled dedicated-host mode covering general host ingress, non-NPMi service exceptions and an expressly authorized host-wide default-deny policy.
- C — Custom firewall management boundary.

Advice presented: the initial written recommendation was A as the ordinary safe product boundary. The subsequent owner-facing comparison recommended B for dedicated public NPMi servers, provided full-host control is expressly enabled and never assumed. Both presentations offered the same material options. The owner selected B. Full-host management concerns ingress, not general router, outbound filtering or enterprise firewall functionality.

#### Owner's verbatim answer

> Q-032 — My decision: NPMi-scoped firewall with optional full host firewall management

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-010 | NPMi MUST provide three distinct firewall management choices: unmanaged, NPMi-scoped management, and explicitly authorized full-host ingress management. Deployment topology and Docker network mode MUST remain separate from management scope. Neither a public IP address nor installation on a dedicated host constitutes authorization for full-host management. | Install in each applicable topology, exercise each supported management choice and verify that full-host enforcement cannot be enabled implicitly by network detection, installation, upgrade or migration. |
| FW-011 | NPMi-scoped management MUST enforce approved ingress policy at the actual NPMi packet path, including applicable container ingress, host-local listeners and forwarded/published endpoints, while preserving unrelated host/container traffic and rules. | Send real IPv4/IPv6 TCP/UDP traffic to protected and unrelated services in applicable network modes; inspect actual rule counters, reachability and ownership before and after configuration changes. |
| FW-012 | Explicit full-host management MUST support general ingress filtering on an authorized dedicated Docker host, including non-NPMi host services, operator-defined host-service exceptions, SSH/recovery access and an explicitly authorized host-wide default-deny policy. The UI MUST make the expanded enforcement boundary clear before enabling it. | On a disposable dedicated test host, deliberately authorize full-host management, configure NPMi and non-NPMi service exceptions, and test permitted and denied traffic and default-deny behavior with real clients. Verify ordinary NPMi-scoped operation does not apply this policy. |
| FW-013 | Full-host management MUST account for actual host-local and applicable Docker-published ingress paths, IPv4 and IPv6, established/related traffic and necessary network-control traffic. It MUST NOT falsely claim that a container-local policy or host INPUT-only policy protects all relevant host ingress. Exact hook and rule implementation remain OPEN. | Qualify actual host and published-container ingress under both address families, including connection tracking and necessary IPv6 neighbor discovery/control traffic. Demonstrate effective filtering at every advertised boundary and report unsupported paths explicitly. |
| FW-014 | Full-host management MUST include validated activation, explicit authorization, lockout prevention, preservation of authorized management and recovery access, and a recoverable failure path. A firewall policy change MUST NOT silently cut off the operator's approved recovery path. Exact confirmation, rollback and recovery mechanics remain OPEN. | Test invalid rules, interruption during activation, incorrect management CIDRs, deliberate denial of recovery access and failed verification on disposable infrastructure; verify safe rejection or recovery, retained last known-good policy and accurate status. |
| FW-015 | NPMi MUST preserve unrelated firewall and Docker networking configuration outside its explicitly authorized scope. Full-host authorization MUST NOT imply permission to flush third-party rules, rewrite Docker networking, take control of upstream routers or modify unrelated host configuration. | Populate third-party and Docker-managed rules, exercise each mode and mode transition, and verify ownership boundaries, preservation of unrelated configuration and actual connectivity. |
| FW-016 | Switching between unmanaged, scoped and full-host management MUST be deliberate, validated and recoverable. Relinquishing management MUST remove or deactivate only NPMi-owned enforcement according to a documented transition policy, clearly communicate the resulting protection boundary and avoid silently claiming protection that no longer exists. | Exercise activation, scope expansion, scope reduction, relinquishment, restart and failed transitions. Inspect actual rules and traffic and verify clear status, preserved unrelated rules and authorized recovery access. |
| FW-017 | All firewall management modes MUST preserve the approved single-container architecture and selective privilege policy. NPMi MUST verify that its actual network namespace and authorized privileges permit the selected enforcement scope; unsupported combinations MUST be explicitly reported and resolved rather than silently downgraded or falsely marked protected. | Qualify real namespace/capability boundaries in applicable supported environments; test insufficient permissions and unsupported host/network combinations, and inspect runtime inventory for unapproved sidecars, agents or unrestricted privileges. |
| FW-018 | Firewall scope MUST remain practical under GOV-002. Full-host management is an optional ingress firewall feature, not an authorization to build a general router, NAT management suite, VPN, IDS/IPS, outbound policy manager or enterprise firewall platform. Maintain approved application-layer access controls independently of the selected firewall scope. | Review UI/API scope, deployment inventory and actual application-level enforcement across all three modes; confirm no unapproved features or additional permanent services. |

#### Scope, restrictions and operational implications

- Option B is approved; retain all three deployment topologies under FW-002–004 and all prior requirements. Scoped management and unmanaged operation remain supported.
- Full-host management is explicitly opt-in and applies only where NPMi can actually enforce the authorized host ingress boundary. It is not inferred from direct public exposure, host networking, or possession of a public address.
- No particular firewall backend, table/chain structure, kernel capability, namespace mechanism, default management mode, default rule exceptions, host access recovery mechanism or privilege escalation method is approved here.
- A directly addressed container's ingress and the Docker host's ingress are different scopes. Full-host management from such a container is not automatically feasible or equivalent to filtering its own namespace.
- Full-host management is authorized in principle, not permission to change any current production firewall. Existing third-party firewall coexistence and the single-container/selective-privilege constraints remain binding.
- The initial document recommendation and final owner-facing recommendation differed, as recorded above; the owner explicitly selected B, so there is no ambiguity in the approved scope.
- No application code, actual firewall configuration, production infrastructure, deployment, release artifact or runtime test has been changed.

#### Required verification

Qualify the three management scopes against the three approved deployment topologies and applicable Docker networking modes using disposable test environments. Demonstrate actual externally originated IPv4/IPv6 TCP/UDP ingress enforcement, non-NPMi service exceptions in expressly enabled full-host mode, authorized management and recovery access, coexistence with third-party and Docker rules, correct mode transitions and truthful enforcement status. Exercise interrupted activation, invalid policies, insufficient permissions, recovery and restart. Record actual packet-path, rule and connectivity evidence. Explicitly resolve platform or privilege conflicts before implementation or release qualification.

### Q-033 — Firewall backend and host compatibility

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Native nftables management backend, with one unified NPMi rule model for IPv4/IPv6, scoped and full-host management, qualified Docker coexistence and explicit reporting of unsupported managed environments.
- B — Native nftables and separately maintained legacy iptables/ip6tables compatibility backends.
- C — Custom firewall backend requirements.

Advice presented: standardize on native nftables to avoid maintaining two independent firewall engines. Docker's own choice of firewall backend is distinct from NPMi's backend; Docker using iptables does not by itself require NPMi to implement iptables management. Actual packet traversal and coexistence must be qualified.

#### Owner's verbatim answer

> Q-033 — My decision: Native nftables management backend

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-019 | NPMi MUST use native Linux nftables as its sole managed firewall backend, with a common policy model for IPv4 and IPv6 and the approved NPMi-scoped and full-host ingress modes. No separately maintained iptables/ip6tables management backend is authorized. | Inspect implementation and runtime inventory; qualify real IPv4/IPv6 ingress decisions for both managed scopes using nftables and verify that no independent legacy backend is required. |
| FW-020 | NPMi MUST maintain explicit ownership of its managed rules and preserve unrelated nftables, iptables and Docker-managed configuration. It MUST NOT flush unrelated rulesets, change Docker's firewall backend automatically or assume that native nftables alone guarantees coexistence. | Exercise managed rule creation, updates, removal, restart and mode transitions on test hosts with representative existing rules and applicable Docker firewall backends. Compare actual traffic and unrelated rules before and after. |
| FW-021 | Native nftables enforcement MUST attach to the actual authorized packet path for each approved topology and supported network mode. Appropriate address families, hooks, rule priorities, connection state and required network-control traffic MUST be qualified. A successful ruleset load alone MUST NOT count as proof of ingress enforcement. | Send real external TCP/UDP traffic across applicable host-local, bridge/published and directly addressed container paths; inspect observed decisions, counters and actual packet traversal. |
| FW-022 | NPMi MUST detect and report whether the required nftables facilities, network namespace access and explicitly authorized privileges are available for the selected management scope. It MUST NOT silently fall back to iptables, unmanaged operation or a narrower enforcement boundary while reporting successful managed protection. | Exercise missing kernel facilities, insufficient privileges, incompatible namespaces and unsupported environments; verify truthful status, actionable errors and explicit operator choice for any mode change. |
| FW-023 | nftables changes MUST follow the approved validated, recoverable firewall activation workflow, preserve last known-good enforcement on failure where possible, prevent management lockout and support safe removal of only NPMi-owned enforcement. Exact transaction, persistence and recovery mechanics remain OPEN. | Inject invalid rules, interrupted updates, conflicts and failed activation on disposable test hosts; verify actual retained or recovered enforcement, authorized recovery access and unrelated traffic. |
| FW-024 | Managed firewall compatibility MUST be established through an explicit platform, topology, network-mode and management-scope qualification matrix. Unmanaged deployment compatibility MUST NOT be represented as managed firewall compatibility. Material gaps against the approved universal Docker compatibility goals MUST be identified and resolved with the owner. | Qualify actual supported Linux environments and assess Docker Desktop, rootless Docker, NAS and other constrained environments; document capabilities, real test evidence, unsupported combinations and unresolved blockers. |
| FW-025 | The nftables backend MUST remain within the approved single-container, shared-codebase and selective-privilege architecture. No firewall sidecar, permanent separate agent, unrestricted privileged container or unrestricted Docker socket is authorized by this decision. | Review actual deployment, capabilities, process inventory and implementation against LOCK-001, DEP-050–055 and FW-001–018; verify selected managed scopes using only approved privileges. |

#### Scope, restrictions and operational implications

- Option A is approved. The separate legacy iptables/ip6tables backend in option B is not approved. Preserve all approved firewall modes and three deployment topologies.
- Native nftables is a backend selection, not approval of a particular Go library, command invocation, netlink implementation, namespace entry mechanism, capability grant, table/chain layout, hook priority or Docker daemon modification.
- Existing Docker iptables or nftables rules may coexist with NPMi's managed scope only where actual behavior has been qualified. Do not promise that NPMi-owned rules override every other firewall policy or that an NPMi allow rule guarantees external reachability.
- Managed enforcement on Docker Desktop, rootless Docker, constrained NAS platforms and other environments has not been established. Full-host management requires an actual authorized host enforcement boundary. Resolve material gaps explicitly; do not silently relax privileges or substitute unmanaged operation for approved managed features.
- No application code, firewall rules, production infrastructure, deployment, release artifact or runtime tests have been changed.

#### Required verification

Qualify native nftables using disposable infrastructure and real external IPv4/IPv6 TCP/UDP traffic across applicable topology, network-mode and management-scope combinations. Verify coexistence with existing host and Docker rules, actual ingress enforcement, necessary network-control traffic, rule ownership, lockout prevention, interrupted activation, recovery, safe relinquishment and restart. Test unavailable facilities and privileges and document platform limitations. Confirm the single-container and selective-privilege constraints. Record actual packet-path and rule evidence; do not claim a platform is qualified from syntax or package availability alone.

### Q-034 — Firewall rule policy and operator controls

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Automatic firewall rules with practical manual exceptions: listener-aware HTTP/HTTPS and stream ingress rules, trusted-source Admin restrictions, explicit allow/deny IPv4/IPv6 source restrictions, manual TCP/UDP host-service exceptions in full-host mode, optional full-host default deny, effective rule display and safe recovery.
- B — All of A plus a general ordered ingress rule editor supporting additional address, interface and priority matching.
- C — Custom firewall rule requirements.

Advice presented: A provides the principal benefits of integrated reverse-proxy firewall management without recreating a general firewall appliance. Automatically managed rules must respect configured restrictions. Illustrated rules, addresses and management selections were examples, not approved defaults.

#### Owner's verbatim answer

> Q-034 — My decision: Automatic firewall rules with practical manual exceptions

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-026 | In either managed scope, NPMi MUST automatically maintain ingress rules for its enabled HTTP/HTTPS and TCP/UDP stream listeners according to their configured ingress policies. Rules MUST follow successfully activated listener creation, modification, disabling and deletion, with correct address family, transport, address and port scope. Shared listeners MUST retain their required rules while still referenced. | Exercise real traffic before and after listener lifecycle changes, including shared HTTP/HTTPS listeners, TCP/UDP port changes and IPv4/IPv6 bindings. Verify no stale or prematurely removed permissions and inspect actual effective packet paths. |
| FW-027 | Managed firewall rules MUST enforce approved trusted-source Admin restrictions and preserve explicitly authorized management/recovery access. Automatic public listener rules MUST NOT accidentally expose the Admin listener or override its restrictions. | Test permitted and unpermitted management sources, conflicting port/address configurations, listener changes and failed activation. Verify independent Admin availability from authorized sources and rejection from unauthorized sources. |
| FW-028 | NPMi MUST provide straightforward structured manual allow/deny restrictions using source IPv4/IPv6 addresses and CIDRs for applicable NPMi-controlled ingress. Automatic rules MUST respect configured restrictions and MUST NOT silently override an intentional restriction. Exact network-rule precedence remains OPEN. | Configure source restrictions and test actual TCP/UDP requests, overlapping CIDRs, permitted/blocked sources and changes to automatically managed listeners against the subsequently approved precedence policy. |
| FW-029 | Explicitly authorized full-host mode MUST support structured operator-defined TCP/UDP host-service exceptions, including SSH and other non-NPMi ports, and retain the approved optional host-wide default-deny policy. NPMi-scoped mode MUST NOT use these controls to take over unrelated host services. | On disposable dedicated infrastructure, configure non-NPMi service exceptions and exercise actual allowed/denied traffic and authorized recovery access. Verify scoped and unmanaged modes do not enforce unauthorized host-wide rules. |
| FW-030 | The firewall interface MUST distinguish automatically managed rules from manual rules, display their actual scope, source, protocol, destination listener or service port and effective action as applicable, and accurately communicate active enforcement, conflicts, errors and external-firewall limitations. | Compare UI/API rule information with effective nftables state, rule counters and real traffic in each applicable management mode. Test unavailable privileges and failed activation without misleading success status. |
| FW-031 | Automatic and manual rule changes MUST participate in the approved validated activation, recovery and ownership workflow. Listener and firewall changes MUST be coordinated so that a failed activation does not leave unintended ingress exposure, silently remove working protection or disrupt unrelated traffic. | Inject failures during listener and firewall changes, concurrent edits, restart and transitions to unmanaged operation. Verify actual known-good listener and rule behavior, safe recovery and unrelated-service continuity. |
| FW-032 | The rule interface MUST remain practical and structured under GOV-002. No general ordered ingress rule editor, user-defined rule priorities, arbitrary raw nftables scripting, interface-specific rule engine, NAT/router controls, outbound firewall management or additional permanent service is authorized by this decision. | Review UI/API capabilities, runtime inventory and effective ownership against approved scope and nftables-only architecture. Demonstrate ordinary listener and manual exception management without raw rules or rule ordering. |

#### Scope, restrictions and operational implications

- Option A is approved; the expanded ordered custom editor in option B is not approved. Preserve FW-001–025, including all three deployment topologies, all three management scopes, native nftables and the single-container/selective-privilege constraints.
- Network firewall source restrictions are not HTTP Access Lists. The approved HTTP multi-list deny precedence does not automatically establish the low-level nftables rule policy.
- Ordinary automatic listener lifecycle, management protection, usable recovery and effective rule reporting are required consequences of the approved feature, not new scope questions.
- Exact default management scope, initial policy activation, manual allow/deny precedence, treatment of unmatched traffic, port-range controls, existing connection behavior, essential network-control traffic, rule hooks, privilege mechanism and recovery procedure remain OPEN where material. Q-035 addresses the practical managed ingress policy and activation defaults.
- No example IP address, service port exception, rule action or default selection is adopted from the illustrative UI. No actual firewall rules, code, deployment or runtime tests have been changed.

#### Required verification

Qualify automatic listener lifecycle and shared-listener behavior, structured manual source restrictions, full-host service exceptions, authorized management/recovery access and optional host-wide default deny using real external IPv4/IPv6 TCP/UDP clients. Compare the actual effective rule and listener states with management reporting. Exercise overlapping restrictions under the approved precedence policy, failed and concurrent activation, restart, scope transitions and unrelated-rule preservation. Record packet-path and traffic evidence on disposable supported environments, not just successful syntax validation.

### Q-035 — Managed ingress defaults and explicit restriction precedence

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Listener-aware default-deny policy within the authorized scope: automatically permit enabled public listeners unless explicitly restricted, restrict Admin to approved trusted sources, enforce explicit denies and configured source allowlists, preserve necessary system and recovery traffic, and require separate explicit authorization for full-host management and host-wide default deny.
- B — Permissive managed baseline with explicit restrictions; defer otherwise unclassified ingress to existing firewall policy unless restrictive policy is explicitly enabled.
- C — Custom default firewall policy.

Advice presented: A is the appropriate secure baseline for Internet-facing deployments, without requiring duplicate manual rules for enabled NPMi listeners. NPMi-only management must not become host-wide enforcement. Example ports, CIDRs and service exceptions were illustrative, not approved defaults.

#### Owner's verbatim answer

> Q-035 — My decision: Listener-aware default-deny policy

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-033 | Managed ingress MUST use a listener-aware default-deny policy within the explicitly authorized NPMi enforcement boundary. Enabled public HTTP/HTTPS and stream listeners MUST be permitted from any source unless an applicable configured restriction limits them. Unconfigured or unauthorized ingress within that boundary MUST be denied, subject to necessary network-control traffic and approved recovery access. | Use real external IPv4/IPv6 TCP/UDP clients against enabled, disabled, restricted and unconfigured endpoints; verify actual traffic decisions, rule scope and necessary network-control traffic. |
| FW-034 | Admin ingress MUST be limited to explicitly approved trusted sources and authorized recovery paths, independently of public-listener permission. Automatic public rules MUST NOT override management restrictions. | Exercise permitted and unpermitted management sources, public listener changes and binding conflicts; verify real Admin reachability and independent operation. |
| FW-035 | Within applicable managed ingress restrictions, an explicit matching deny MUST take precedence over ordinary grants. Where a source allowlist is configured, unmatched sources MUST be denied. The effective policy MUST NOT depend on the insertion or display order of manual exceptions. Invalid restrictions that would compromise the approved recovery path MUST be rejected or safely recovered rather than silently locking out the operator. | Test overlapping allow/deny IPv4 and IPv6 CIDRs, unmatched sources, rule permutations and conflicting management/recovery restrictions with real traffic. Verify deterministic results and safe handling of invalid recovery configurations. |
| FW-036 | In NPMi-scoped mode, default deny MUST apply only to the authorized NPMi-controlled ingress boundary. Unrelated host and container traffic MUST remain subject to existing policy; NPMi MUST NOT take ownership of unrelated services merely because they share an address, interface or Docker host. | Run unrelated host and container services alongside NPMi; exercise default deny and listener lifecycle changes in the applicable network topologies and verify unrelated traffic and rules remain intact. |
| FW-037 | Full-host management and host-wide default deny MUST require explicit authorization, never inferred from a public address, topology or network mode. Once host-wide default deny is expressly authorized, permit configured listener and host-service exceptions and necessary system/recovery traffic, and deny remaining ingress within that authorized scope. | Exercise scoped operation, explicit full-host activation with and without separately authorized host-wide default deny, non-NPMi service exceptions, SSH/recovery access and unrelated-rule preservation on disposable infrastructure. |
| FW-038 | Before activating restrictive ingress policy, NPMi MUST verify the authorized recovery path and use a validated, recoverable activation procedure. Preserve required system/network-control traffic, including necessary IPv6 control traffic, and qualify handling of established/related connections. Exact technical verification, connection-state and rollback mechanics remain OPEN. | Inject invalid policy, failed verification, interruption and loss of connectivity on disposable infrastructure. Verify safe rejection or recovery, real authorized access, necessary network operation and accurate status. |
| FW-039 | Management reporting MUST distinguish NPMi policy decisions from actual overall reachability and existing external or host firewall restrictions. A locally permitted listener MUST NOT be claimed externally reachable without evidence. Unmanaged mode MUST remain available and MUST NOT be described as managed protection. | Compare effective nftables rules, actual local/external traffic and UI/API status in all applicable modes, including upstream filtering, missing privileges and failed activation. |
| FW-040 | The approved policy MUST use native nftables and the existing structured automatic/manual rule model without introducing an ordered rule editor, unapproved privileges, additional permanent service or mandatory firewall companion. | Review architecture, privileges, runtime inventory and effective rules against FW-001–032 and GOV-002. Verify the policy in the three approved topologies and applicable network/management modes. |

#### Scope, restrictions and operational implications

- Option A is approved; option B is not the ordinary managed baseline. Full-host scope and host-wide default deny remain explicitly authorized choices as established in Q-032. No default management-mode selection is implied.
- Deny precedence concerns network firewall restrictions, distinct from HTTP Access List composition. Required system and recovery handling must be designed and qualified without allowing a silent management lockout or unintended security bypass.
- The precise ownership boundary of an NPMi-scoped endpoint on a shared public host, hook/priority selection, connection-state handling, essential network-control exceptions, activation/recovery mechanism and required privileges remain OPEN where material. Do not interpret default deny as permission to filter every unconfigured port on a shared host.
- Existing external filters can still block traffic that NPMi permits; coexistence and actual enforcement require qualification. No firewall rule, host configuration, application code, deployment or runtime test has been changed.

#### Required verification

Qualify actual listener-aware default deny in each applicable approved deployment topology and network/management mode using real external IPv4/IPv6 TCP/UDP traffic. Test public listeners, restricted listeners, explicit deny conflicts, unmatched sources, Admin and authorized recovery access, unrelated services and optional explicitly authorized host-wide default deny. Exercise necessary network-control traffic, established connections, failed activation and recovery, rule ownership, coexistence and truthful status. Record actual traffic and packet-path evidence rather than relying on syntax checks.

### Q-036 — IPv6 connectivity and address management scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Native IPv4/IPv6 support using existing network connectivity, including IPv4-only, dual-stack and applicable IPv6-only operation, configurable listener addresses, IPv6 destinations and streams, access restrictions, accurate client metadata and native nftables enforcement. Use operator-provided addresses and routes rather than provisioning network connectivity.
- B — Native dual-stack support with IPv6 network provisioning, including possible host address, route and tunnel provisioning.
- C — Custom IPv6 requirements.

Advice presented: NPMi should use the operator's existing network, including externally provided routed IPv6 or tunnel-broker connectivity, without becoming a network provisioning or routing platform. IPv6 support requires actual working traffic, not merely acceptance of IPv6 address strings.

#### Owner's verbatim answer

> Q-036 — My decision: Native IPv4/IPv6 support using existing network connectivity

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| FW-041 | NPMi MUST support native IPv4-only, dual-stack and IPv6-only operation where underlying network infrastructure and required external dependencies permit it. Use existing assigned or routed addresses and connectivity; do not require a particular tunnel broker or IPv4 NAT design. | Qualify actual traffic in IPv4-only, dual-stack and applicable IPv6-only environments. Identify dependency or infrastructure limitations explicitly rather than claim universal IPv6-only operation. |
| FW-042 | NPMi MUST support configurable IPv4/IPv6 listener bindings and IPv4/IPv6 upstream destinations, including valid address literals and DNS resolution. Frontend and backend address families MUST be independently selectable where both required paths are reachable; support IPv4-to-IPv6 and IPv6-to-IPv4 proxying without requiring address-family translation infrastructure inside NPMi. | Exercise all four reachable frontend/backend family combinations with real HTTP/HTTPS traffic; verify correct IPv6 literal parsing, hostname resolution, listener binding and actionable errors for unreachable destinations or unavailable addresses. |
| FW-043 | Native IPv6 support MUST extend to applicable TCP/UDP streams, pools, health checks, SNI/TLS handling and outbound PROXY protocol within their previously approved protocol and capability limits. IPv6 client metadata MUST accurately reflect available trusted connection information. | Exercise real IPv6 TCP and UDP traffic, compatible TLS streams, upstream failure/recovery and applicable PROXY headers. Compare observed addresses and routing with reported state. |
| FW-044 | IPv6 source restrictions MUST work in the approved HTTP Access Lists, management trusted networks and managed nftables ingress policies, including IPv6 CIDRs and deterministic deny precedence within the respective approved policies. Preserve necessary IPv6 network-control traffic and recovery access. | Test actual IPv6 permitted/denied clients, overlapping CIDRs, trusted forwarding and spoofing resistance, management access, neighbor discovery and necessary ICMPv6/control traffic in disposable environments. |
| FW-045 | NPMi MUST qualify applicable IPv6 listener, publication and ingress paths in the three approved deployment topologies and supported network/management modes, including directly routed addresses behind upstream firewalls without assuming NAT. Actual local address availability, listener state, publication and managed enforcement MUST be accurately reported. | Test host, bridge/published and directly addressed container paths where supported, including routed IPv6 behind an upstream firewall. Verify actual traffic and nftables counters, and document unsupported combinations or unavailable connectivity. |
| FW-046 | Existing IPv6 connectivity provided by the operator, including externally provisioned tunnels and routed networks, MUST be usable when compatible. NPMi MUST NOT provision host addresses, manage routes, router advertisements, DHCPv6, tunnel brokers or upstream routers under this decision. | Deploy against representative preconfigured IPv6 networks and inspect host configuration before and after installation, configuration changes and restart. Verify no unauthorized network provisioning or routing changes. |
| FW-047 | IPv6 integration MUST preserve the single-container, shared-codebase and selective-privilege architecture, practical configuration workflow and existing certificate, proxy, firewall and independent administration requirements. Certificate challenge reachability and other external dependencies MUST be qualified according to actual address-family support. | Review architecture and actual runtime capabilities; test compatible ACME challenge paths, management HTTPS and unrelated service continuity. Document material limitations and resolve them with the owner rather than silently downgrade or falsely advertise functionality. |

#### Scope, restrictions and operational implications

- Option A is approved; network provisioning in option B is not approved. Preserve FW-001–040 and previously approved deployment, proxy, certificate and security functionality.
- Native IPv6 is not an optional text-only compatibility feature. Where infrastructure supports it, real traffic, correct metadata and effective filtering are required.
- Cross-family proxying means NPMi accepts a connection on one address family and establishes its own connection to a reachable backend on the other; it does not require NPMi to implement NAT64, a router or a tunnel.
- Exact address-family selection and DNS resolution behavior, direct-address driver support, IPv6-only external dependency availability, managed firewall privileges, hooks and recovery implementation remain OPEN where material. No particular networking library, host route change or additional privilege is authorized.
- The managed firewall compatibility matrix and its privilege/namespace qualification remain unresolved. Do not treat the transition to the NPMX phase as resolution of these blockers.
- No application code, network addresses, routes, firewall rules, production configuration, deployment, release artifact or runtime test has been changed.

#### Required verification

Use real IPv4-only, dual-stack and applicable IPv6-only environments to verify listeners, all reachable frontend/backend address-family combinations, TCP/UDP streams, health checks, TLS, client metadata, Access Lists, trusted Admin access and native nftables rules. Qualify actual ingress and publication in applicable deployment modes, routed IPv6 without NAT, necessary network-control traffic, certificate challenge reachability and accurate reporting of missing infrastructure. Confirm no unauthorized provisioning and preserve recovery and independent administration. Record actual runtime and packet-path evidence and explicitly resolve material platform limitations.

### Q-037 — NPMX cluster topology and configuration authority

Date: 2026-11-29
Status: APPROVED — explicit owner decision, hybrid primary-led multi-writer architecture with temporary and permanent promotion. Neither presented option alone captures the approved scope.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Single authoritative writable primary with multiple independently serving secondaries; shared edits restricted to the primary and explicit controlled promotion.
- B — Multi-writer cluster with configuration editing on any node, requiring qualified conflict handling and coordination.
- C — Custom NPMX cluster architecture.

Advice presented: a single configuration authority is simpler to coordinate and recover than unrestricted multi-writer replication; independent secondary traffic must survive primary outages. Neither automatic promotion nor a distributed consensus engine was proposed as an approved requirement. The owner instead selected B with an explicit hybrid primary-led model.

#### Owner's verbatim answer

> Q-037 — My decision: Multi-writer cluster with configuration editing on any node
> Additional binding requirements: I want a mixture, with a single primary node, but multi-writer cluster where any node can edit config. But big emphasis on the primary, secondaries can be promoted either temporarily (and merged into the primary later), or permanently.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-001 | NPMX MUST support a primary-led multi-writer cluster with one designated primary and one or more paired secondaries. The primary MUST retain an explicit, meaningful leadership role, while normal shared configuration editing MUST be available to authorized operators on any node, not only the primary. The precise commit/coordination authority and partition behavior remain OPEN in Q-038. | Establish a three-node cluster, inspect role/identity status, and perform authorized shared configuration edits from the primary and both secondaries. Verify accepted edits become effective throughout the applicable cluster according to the approved consistency contract. |
| NPX-002 | Shared configuration edits initiated from any node MUST retain the approved validation, activation, known-good recovery and authorization guarantees. NPMi MUST distinguish edits submitted, accepted, committed and applied on each node where these states differ; it MUST NOT report cluster-wide success solely because a local form was saved. | Submit edits from each role, including invalid and conflicting edits, and exercise communication and activation failures. Compare actual committed revisions, per-node effective configurations, real proxy traffic and status. |
| NPX-003 | NPMX MUST support explicit temporary promotion of an eligible secondary, retaining the identity of the designated original primary and the information necessary to reconcile changes back into it later. Temporary promotion MUST allow meaningful shared configuration management during the temporary leadership period and MUST NOT silently become permanent promotion. | Interrupt the designated primary, deliberately promote a secondary temporarily, perform representative configuration changes, restore communication and exercise the subsequently approved reconciliation and return-to-primary workflow. Verify role identity and preservation of accepted changes. |
| NPX-004 | NPMX MUST support reconciliation/merge of shared configuration changes made under temporary promotion into the original primary when it returns. Nonconflicting accepted changes MUST NOT be discarded merely because the original primary resumes leadership. Concurrent or incompatible changes MUST be detected and resolved under an explicitly approved policy, not silently overwritten by a returning primary, secondary, or stale snapshot. | Create distinct and conflicting changes across a temporary leadership period and recovery, including edits, additions and deletions. Verify nonconflicting changes survive, conflicts follow the approved resolution workflow, and the original primary can resume its intended role with reconciled effective state. |
| NPX-005 | NPMX MUST support explicit permanent promotion of an eligible secondary to designated primary, with a controlled transition of existing roles and peer relationships. Permanent promotion MUST NOT be reversed automatically when a former primary reconnects. Existing peer identities, data and histories MUST NOT be silently reset or duplicated. | Deliberately promote a secondary permanently, reconnect the former primary, and verify the new designated primary remains authoritative under the approved role-transition policy, peer identities persist, and accepted configuration is preserved. |
| NPX-006 | Temporary and permanent promotion MUST be distinguishable, deliberate, authorized operations. Automatic primary promotion remains prohibited under LOCK-005. The cluster MUST provide safeguards against incompatible concurrent leadership claims, stale authority, replay and silent loss of acknowledged changes, and MUST truthfully report uncertainty when a partition prevents verification. Do not imply that manual promotion alone proves the former primary has stopped accepting writes. | Exercise primary outage, partition, attempted concurrent promotion, stale reconnect, unauthorized promotion and interrupted transitions. Verify the approved fencing/coordination and conflict policy, accurate status and no automatic promotion or silent overwrite. Exact safeguards remain OPEN. |
| NPX-007 | Every paired node MUST independently continue serving its last known-good active proxy configuration and retain accessible authorized local administration when cluster communication or the primary becomes unavailable. A cluster synchronization failure MUST NOT itself stop unrelated working proxy traffic. Availability of shared configuration writes while disconnected remains a separate decision. | Disconnect each node and stop the primary while exercising real proxy/stream traffic and local administration; test failed synchronization and recovery, inspecting effective configuration and service continuity. |
| NPX-008 | NPMX MUST distinguish shared configuration from node-local configuration and maintain stable node/peer identities, authenticated encrypted communication, and explicit reconnect semantics. The hybrid multi-writer requirement MUST NOT be implemented by indiscriminately copying all local settings or replacing node identities with primary snapshots. Exact replication inventory and pairing/reconnect mechanisms remain OPEN. | Exercise paired nodes with distinct local settings and identities, normal synchronization, disconnection/reconnection and stale data; verify shared changes propagate as approved while local settings and peer identity remain intact. |
| NPX-009 | The hybrid architecture MUST remain practical under GOV-002 and the approved single-container model. Use only the coordination complexity necessary to fulfill actual multi-node editing, meaningful primary leadership, controlled promotion and reconciliation. No particular consensus algorithm, external coordinator, mandatory shared database, additional permanent container or automatic public traffic failover is authorized by this decision. | Review the proposed architecture, dependency and process inventory and requirement traceability; qualify normal operation and failure scenarios against the approved coordination contract before making reliability claims. |

#### Scope, restrictions and operational implications

- The owner's combined decision supersedes the either/or framing of A and B. Primary-only editing is not approved. Unrestricted independent writable replicas without a meaningful primary role are not implied.
- Multi-writer is an operator-facing capability: authorized operators can initiate shared edits on any node. It does not yet determine whether every node independently commits shared revisions or submits them to the current primary for coordination.
- Temporary promotion must be reversible through reconciliation into the original primary; permanent promotion establishes a new designated primary. Returning to the original primary after temporary promotion must not mean replacing the temporary node's changes with an old snapshot.
- LOCK-005 remains binding: preserve identities and roles during migration and prohibit automatic promotion. Explicit owner-authorized role changes are allowed under the approved promotion operations.
- Exact normal write coordination, disconnected-write policy, conflict resolution, promotion authorization and fencing, revision history and deletion handling, replication scope, certificate/secret synchronization, pairing/reconnect, version compatibility and database topology remain OPEN. Q-038 addresses the central consistency decision.
- Independent proxy runtime does not imply automatic client traffic failover, virtual IP transfer or upstream router management.
- No implementation, cluster configuration, production data, peer roles, deployment or runtime tests have been changed.

#### Required verification

Use a multi-node cluster with real proxy and stream traffic to qualify shared editing from every role, meaningful primary leadership, independent service operation, temporary promotion and reconciliation into the original primary, permanent promotion and former-primary reconnect. Exercise additions, edits and deletions, concurrent conflicting changes, partitions, stale snapshots, unauthorized and simultaneous promotion attempts, interrupted activation and recovery. Verify accepted configuration and effective per-node state, preserved identities and local settings, and truthful synchronization/leadership status. Qualify the subsequently approved consistency and promotion safeguards before claiming protection from conflicting leadership or lost writes.

### Q-038 — Primary-led multi-writer coordination and reconciliation

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Primary-coordinated multi-writer editing. Any connected node can originate shared edits; the currently authorized primary coordinates normal shared commits and distributes accepted revisions. Disconnected secondaries can administer local settings and serve their last known-good configuration but cannot independently commit shared edits unless explicitly promoted. Record temporary-primary changes durably relative to a common revision, reconcile them into the original primary before returning authority, merge nonconflicting changes where safe, and explicitly resolve genuine conflicts without silent last-write-wins.
- B — Independent multi-writer commits with primary-led reconciliation, including shared commits by disconnected nodes without promotion. This permits partition-time configuration divergence and requires greater consistency and reconciliation complexity.
- C — Custom write coordination policy.

Advice presented: A preserves the owner's ability to edit on any connected node while giving the primary meaningful coordination responsibility. Explicit temporary promotion permits shared configuration management during primary unavailability. Both options preserve independent proxy runtime and deliberate temporary/permanent promotion. A designation alone does not establish safe exclusive leadership during a partition; promotion safeguards remain a material separate decision. The illustrated three-node architecture is explanatory, not a required cluster size or final UI.

#### Owner's verbatim answer

> Q-038 — My decision: Primary-coordinated multi-writer editing

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-010 | Any authorized operator on any connected NPMX node MUST be able to originate shared configuration edits. The currently authorized primary MUST coordinate shared commits, assign coherent revisions and distribute accepted changes to applicable peers. Secondary-originated edits MUST use the same validation and authorization contract as primary-originated edits; a secondary MUST NOT silently commit an independent competing shared revision. | Use at least three nodes; submit edits from each role and concurrent submissions from different nodes. Verify coordinated revision history, actual effective routing, authorization and truthful per-node activation results. |
| NPX-011 | A disconnected secondary MUST continue serving its last known-good configuration and permit authorized node-local administration. It MUST NOT independently commit shared edits without explicit promotion under the approved safeguards. The interface MUST clearly explain shared-edit unavailability and MUST NOT present unsent or uncommitted edits as successful saves. | Isolate a secondary and independently stop the primary while exercising live proxy/stream traffic. Verify local administration works, shared writes are not silently accepted, and recovery does not unexpectedly apply abandoned edits. |
| NPX-012 | Shared changes MUST follow the approved immediate validated Save and Apply workflow, coordinated through the authorized primary and independently validated/activated on applicable peers. A committed revision and a node's actual active revision MUST be distinguishable. A node activation failure MUST preserve its last known-good runtime and report incomplete synchronization rather than falsely claim cluster-wide success. | Submit valid and invalid edits, inject a secondary activation failure and interrupt replication. Verify actual traffic, authoritative revisions, per-node active revisions, diagnostics and recovery. Exact acknowledgment and retry contract remains OPEN. |
| NPX-013 | Accepted shared revisions, including creations, modifications and deletions, MUST be durably tracked sufficiently to prevent silent loss or resurrection during reconnect, interrupted replication, promotion and reconciliation. Protect against stale snapshots, duplicated/replayed changes and unintended replacement of newer state. | Exercise additions, edits and deletions; interrupt and replay synchronization, restart nodes and reconnect a stale peer. Compare revision history, effective state and actual service behavior; verify deleted objects are not silently resurrected. |
| NPX-014 | An explicitly temporarily promoted secondary MUST retain sufficient durable history relative to a common revision to reconcile accepted shared changes into the original designated primary. Nonconflicting changes MUST be automatically combined where safe, with full effective configuration validation. Genuine conflicts, including incompatible updates and edit-versus-delete cases, MUST be identified for explicit operator resolution rather than silently resolved through last-write-wins or replacement by an older snapshot. | Temporarily promote a secondary, make representative shared changes and reintroduce the original primary with both compatible and conflicting revisions. Verify compatible changes are retained, conflicts are surfaced and resolved deliberately, and invalid merged configurations are not activated. Exact merge granularity and resolution UI remain OPEN. |
| NPX-015 | Restoration of original-primary authority after temporary promotion MUST occur only through the approved reconciliation and controlled authority-return procedure. The original primary's reconnect MUST NOT itself discard temporary-primary changes, terminate temporary leadership prematurely, or create simultaneous unverified authority. Permanent promotion MUST preserve its distinct semantics under NPX-005. | Exercise original-primary return, interrupted reconciliation, unresolved conflicts and completed return of authority; separately verify permanent promotion and former-primary reconnect. Inspect durable roles, revisions, actual writable authority and traffic continuity. |
| NPX-016 | The cluster MUST distinguish communication failure from confirmed primary shutdown or relinquishment. Promotion and recovery MUST use an explicitly approved authority-transfer/fencing policy; a timeout, unreachable address or manual role label alone MUST NOT be treated as proof of exclusive write authority. No automatic primary promotion is permitted. | Simulate asymmetric network partitions, competing leadership requests, unreachable former leaders and stale reconnects. Verify the subsequently approved safeguards and accurate reporting of uncertainty without silent accepted-write loss. Q-039 resolves the material policy. |
| NPX-017 | Primary-coordinated editing MUST remain within the approved single-container and practical-simplicity architecture. Do not introduce independently writable disconnected replicas, a mandatory shared database, external consensus service or unapproved coordination dependencies merely to implement secondary-originated edits. | Review architecture and runtime inventory; demonstrate normal editing, disconnection, promotion and reconciliation with the approved deployment dependencies. Resolve necessary coordination mechanisms with the owner before implementation. |

#### Scope, restrictions and operational implications

- Option A is approved; independent disconnected shared commits in option B are not approved. Preserve NPX-001–009 and LOCK-005.
- Multi-writer describes where authorized edits can originate, while primary coordination determines normal shared commit authority. Node-local administration remains separate.
- Temporary promotion, reconciliation and permanent promotion remain required. No automatic leadership change or silent last-write-wins policy is authorized.
- The precise promotion/fencing mechanism, acknowledged-write durability guarantees across failures, concurrent-edit granularity, change history retention, replication transport and inventory, certificate/secret handling, peer pairing, mixed-version compatibility and optional shared database remain OPEN where material.
- A disconnected node continuing to serve its existing configuration does not establish that it has the latest revision, that a client will automatically fail over to it, or that exclusive cluster write authority exists.
- No application code, production cluster roles, configuration, data, deployment or runtime tests have been changed.

#### Required verification

Use a real multi-node cluster with live traffic. Qualify authorized shared edits from every connected node, concurrent requests, coherent primary-coordinated revisions, per-node validation and activation, disconnected shared-write rejection and independent local administration. Exercise durable additions/edits/deletions, interruption, duplicate/replayed messages, stale snapshots, temporary promotion, compatible merges, explicit conflict resolution, controlled original-primary restoration and permanent promotion. Verify actual effective traffic, accepted-write preservation and role identity; qualify authority-transfer safeguards before claiming exclusive leadership under partition conditions.

### Q-039 — Temporary and permanent promotion safeguards

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Controlled transfer with manual emergency promotion. Perform a coordinated handoff when the current primary is reachable. When unreachable, allow explicitly authorized temporary or permanent promotion after the administrator confirms isolation of the former primary from shared writes. Show last synchronized revision, known lag and uncertainty. Persist authority transitions, reject stale authority on reconnect, and preserve and reconcile divergent accepted changes. No mandatory quorum or independently verified fencing infrastructure.
- B — Require verified fencing or quorum for promotion when the current primary cannot participate in a coordinated handoff; operator confirmation alone is insufficient.
- C — Custom promotion requirements.

Advice presented: A is practical for manually administered clusters, including two-node deployments. It relies on actual operator isolation during emergencies and cannot independently guarantee exclusive leadership in a partition. An authority-generation record protects informed peers from stale authority but cannot stop an isolated former primary from accepting writes. The example promotion workflow was illustrative, not an approved final visual design.

#### Owner's verbatim answer

> Q-039 — My decision: Controlled transfer with manual emergency promotion

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-018 | NPMX MUST provide an authorized, coordinated leadership handoff when the active primary is reachable. The outgoing primary MUST durably relinquish shared-write authority before the successor assumes it; an interrupted handoff MUST NOT silently enable both nodes as writers. | Perform temporary and permanent reachable-primary handoffs with concurrent edit attempts, interruption and restart at transition boundaries. Verify actual commit authority, durable transition state, peer identities and continued independent traffic. |
| NPX-019 | When the current primary cannot be reached, an authorized administrator MUST be able to initiate emergency temporary or permanent promotion without a mandatory third node, quorum or external fencing service. The workflow MUST require explicit confirmation that the former primary has been isolated from shared writes. Mere heartbeat loss or unreachability MUST NOT trigger promotion or constitute proof of isolation. | Use a two-node cluster with an unreachable primary; test cancellation, absent confirmation, authorized temporary and permanent promotion and unauthorized attempts. Verify no automatic promotion and actual shared-write availability only after the approved deliberate operation. |
| NPX-020 | Before emergency promotion, NPMX MUST present the candidate's last known synchronized revision, known lag, available evidence of primary unavailability and any uncertainty regarding newer accepted changes or continuing former-primary writes. It MUST distinguish operator-confirmed isolation from independently verified isolation and MUST NOT claim guaranteed exclusive leadership based solely on operator confirmation. | Exercise synchronized, lagged and unknown-status candidates and asymmetric partitions. Compare displayed information with actual revision and connectivity evidence; verify clear warnings and no false isolation, synchronization or safety claims. Exact promotion eligibility for lagged candidates remains OPEN. |
| NPX-021 | Each completed authority transition MUST have a durable, authenticated authority-generation/transition record sufficient to identify the authorized active and designated primary, distinguish temporary from permanent promotion, and reject stale or replayed authority claims at informed peers. Restart or reconnect MUST NOT silently reverse permanent promotion or restore the original primary before approved reconciliation. | Exercise restart, replay, stale-primary reconnect, duplicate transition messages and temporary/permanent role transitions. Verify actual acceptance or rejection of shared commits and preservation of identity/history. Exact generation representation and transition protocol remain OPEN. |
| NPX-022 | NPMX MUST detect and explicitly report competing authority claims or divergent accepted revisions when evidence becomes available. If emergency isolation was incorrect or incomplete, preserve both sides' available accepted changes for reconciliation; automatically combine compatible changes only where safe, and require explicit resolution of genuine conflicts. MUST NOT silently select a winner by timestamp, overwrite a branch or claim that authority metadata retroactively fences an isolated writer. | Deliberately violate isolation in a disposable partitioned cluster, produce divergent accepted additions, edits and deletions, then reconnect. Verify conflicting authority and revisions are surfaced, available accepted changes are preserved and reconciliation follows NPX-013–016. |
| NPX-023 | Temporary promotion MUST retain original designated-primary identity and support a controlled reconciliation and return-of-authority operation. Permanent promotion MUST establish a new designated primary and preserve existing peer identities. Neither transition may automatically occur merely because another node is unreachable or reconnects. | Exercise both promotion types, original-primary recovery, interrupted reconciliation, unresolved conflicts and deliberate return of authority; verify persistent roles, effective configuration and no accidental primary reclamation. |
| NPX-024 | Promotion operations MUST require explicit authorization and a clear distinction between ordinary handoff and emergency promotion. Failed, cancelled, unauthorized or incomplete operations MUST provide actionable state and recovery information without falsely reporting successful leadership transfer. Existing independently serving proxy configurations and authorized local administration MUST remain available subject to actual node availability. | Exercise unauthorized API/UI attempts, cancellation, failed persistence, interrupted transitions and independent proxy/stream traffic on surviving nodes. Verify accurate transition status and recovery without unintended data or role resets. Exact elevation and confirmation controls remain OPEN. |
| NPX-025 | The promotion model MUST remain within the approved single-container, primary-coordinated architecture and GOV-002. No mandatory consensus system, external witness, separate coordination service, unrestricted Docker access, host shutdown control or automatic network reconfiguration is authorized. | Demonstrate normal and emergency handoff on two-node and larger clusters and inspect runtime/dependency inventory. Verify no unapproved infrastructure is required and clearly document the operational responsibility for emergency isolation. |

#### Scope, restrictions and operational implications

- Option A is approved. Preserve NPX-001–017 and LOCK-005. Independently verified fencing or quorum is not mandatory; option B is not the approved requirement.
- Emergency promotion relies on the operator actually isolating the former primary from shared writes. NPMX cannot guarantee partition safety when isolation is only operator-confirmed. Do not conceal the possibility of concurrent authority or unavailable unsynchronized revisions.
- Authority-transition metadata must reject stale authority at informed peers, but does not itself prevent an isolated former primary from accepting writes. Competing emergency promotions and incorrect isolation must be qualified with explicit reconciliation and recovery behavior.
- Exact transition protocol, candidate eligibility/lag policy, durable authority representation, authentication/elevation, handling of competing promotions, reconciliation granularity, revision retention and recovery controls remain OPEN where material.
- No automatic public-IP transfer, host shutdown, external firewall changes or client traffic failover is implied.
- No application code, production node role, cluster configuration, live deployment or runtime test has been changed.

#### Required verification

Use disposable two-node and larger clusters with real proxy/stream traffic. Qualify coordinated handoff, administrator-confirmed emergency isolation, temporary/permanent promotion, lag and uncertainty reporting, authorization, restart, interrupted transitions, stale/replayed authority and former-primary reconnect. Deliberately exercise incorrect isolation and competing promotions; verify preservation and reconciliation of available accepted changes and accurate uncertainty reporting rather than claiming guaranteed exclusive leadership. Demonstrate controlled original-primary restoration, permanent role persistence and continued independent traffic. Record actual commit authority, revisions, active configuration and recovery evidence.

### Q-040 — NPMX shared configuration and node-local settings

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Shared service configuration with node-local infrastructure and administration: synchronize logical proxy, redirect, 404, stream, upstream pool and configured health-check policies, reusable Access Lists and necessary credentials, shared error/default-site pages and assets, and required certificates/private keys. Keep node identity, network/listener bindings and publication, management trusted networks, firewall management mode and manual host-service rules, database connection settings, update settings, administrative accounts/sessions, runtime health observations, analytics/logs and backups node-local. Derive local firewall rules from activated shared services and local policy; support explicit deployment-specific local values within a defined safe override boundary.
- B — Shared service, administrative and reusable security configuration: all of A plus synchronized administrative account definitions, roles and applicable reusable security policies, retaining node-local sessions, recovery, infrastructure and runtime state.
- C — Custom synchronization inventory.

Advice presented: A is the practical baseline for independently operating nodes. Synchronize logical service definitions and necessary assets, not rendered NGINX configurations, entire databases or filesystems. Protect each node's infrastructure, administrative identities and recovery settings from peer overwrites. The example node addresses and firewall modes were illustrative, not approved defaults. Certificate renewal ownership and DNS-provider credential distribution were expressly left open.

#### Owner's verbatim answer

> Q-040 — My decision: Shared service configuration with node-local infrastructure and administration

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-026 | NPMX MUST synchronize logical Proxy Hosts, Redirection Hosts, 404 Hosts, Streams, upstream pools, configured health-check policies, reusable HTTP Access Lists and their necessary credentials, shared custom error/Default Site pages and supporting assets, and certificate material required by shared services. Shared references and deletions MUST remain coherent under the approved primary-coordinated revision and activation contract. | Create, edit and delete representative shared objects from different connected nodes; verify their references, assets, accepted revisions, actual HTTP/TCP/UDP traffic and access decisions on applicable peers. Exercise restart, stale reconnect and failed activation. |
| NPX-027 | Node identity, network addresses, local listener bindings and publication details, management trusted networks, firewall management mode and manual host-service rules, database connection settings, update settings, administrative account definitions, roles/permissions, sessions and local recovery access MUST remain node-local. Synchronization and promotion MUST NOT overwrite those settings or silently grant administrative access on another node. | Configure different local values and administrative accounts on multiple nodes, synchronize shared changes and perform both promotion types and reconciliation. Verify each node's identity, authorized management access, account and permission boundaries, database configuration, update configuration and network/firewall state remain intact. |
| NPX-028 | Runtime health observations, analytics, request/connection histories, logs and backups MUST remain node-local. Shared health-check configuration MUST NOT be confused with observed backend health; each node MUST evaluate and report its actual local reachability and routing eligibility independently. | Make the same backend reachable from one node and unavailable from another; verify shared probe settings, independent observations and effective routing. Generate distinct traffic, logs and backup records and verify they are not overwritten or replicated as shared service configuration. |
| NPX-029 | Shared configuration MUST be expressed as portable logical objects and independently rendered, validated and activated against each node's local environment. NPMX MUST NOT implement synchronization by indiscriminately copying active NGINX configuration, entire databases, filesystems or node-local settings. | Use nodes with different listener bindings, network modes and addresses; inspect actual rendered configuration and traffic. Inject an invalid local mapping and verify that the affected node retains last known-good state and reports incomplete activation without corrupting other nodes. |
| NPX-030 | NPMi MUST provide straightforward explicit node-local values for shared configuration where deployment-specific listener/backend addresses or Default Site content differ. The allowable override boundary, inheritance and precedence MUST be documented and qualified; local values MUST NOT silently weaken shared access policy or misrepresent whether a shared revision is active. Exact supported fields and override workflow remain OPEN where material. | Configure distinct applicable local values for the same shared service, verify actual destinations/listeners and selected Default Site content, then synchronize a shared edit. Verify local values persist as intended and prohibited security-policy weakening is rejected or explicitly diagnosed. |
| NPX-031 | Each managed node MUST derive its applicable automatic firewall rules from its successfully activated shared listeners and its own approved node-local firewall scope and restrictions. Synchronization MUST NOT copy a peer's effective nftables ruleset or override local host-service exceptions, management restrictions or unmanaged mode. | Pair nodes using different firewall modes and trusted networks, synchronize listener changes and verify actual IPv4/IPv6 TCP/UDP ingress, local automatic rules, unrelated traffic and preserved manual rules. Exercise activation failure and recovery. |
| NPX-032 | Shared service assets, necessary Access List credentials and certificates/private keys MUST be synchronized only within the authorized shared service scope, using authenticated encrypted communication, protected persistence and appropriately restricted access. Node-local administrative credentials, sessions, recovery secrets and unrelated local secrets MUST NOT be included by implication. Certificate issuance/renewal ownership, ACME account material and DNS-provider credential distribution remain OPEN in Q-041. | Inspect actual replication payload boundaries, transport authentication/encryption, secret redaction, storage permissions and unauthorized access. Verify shared services function using the necessary material and unrelated local secrets do not appear on peers. |
| NPX-033 | Authorization for shared edits, pairing, promotion and synchronization MUST preserve node-local administrative authority and the approved primary coordination policy. A secondary-originated edit MUST have a trustworthy authorization path without requiring synchronization of all administrative accounts or credentials. Exact cross-node authorization assertions and role mapping remain OPEN pending the administrative and pairing contracts. | Use distinct local administrative accounts and permissions on paired nodes; exercise authorized and unauthorized shared edits, forged or replayed requests and revoked peer trust. Verify actual authorization, attribution and revision acceptance without sharing login sessions or local credential stores. |
| NPX-034 | The shared/local separation MUST survive restart, reconnect, temporary/permanent promotion, reconciliation and approved migration. Conflicts, missing shared assets or incompatible local mappings MUST be reported accurately and resolved without silent loss of accepted shared changes, node-local data or effective protection. The architecture MUST remain within the approved single-container and practical-simplicity requirements. | Exercise synchronization, restart, partitions, both promotion types and legacy migration with distinct local state and shared assets. Inspect effective traffic, revisions, identities, permissions and runtime inventory; verify recovery and no unapproved administrative replication or extra services. |

#### Scope, restrictions and operational implications

- Option A is approved. The additional administrative account, role and reusable security-policy synchronization in option B is not approved. The explicitly approved shared HTTP Access Lists and their necessary credentials are not excluded by the node-local administrative-account rule.
- Preserve NPX-001–025, the approved certificate lifecycle, firewall policies and all prior security and migration constraints. Shared configuration editing from any connected node remains mandatory.
- Node-local infrastructure includes firewall management scope, host-service exceptions, network bindings and management access; automatic local listener rules are derived locally, not received as effective host firewall state.
- Shared service certificate material is distinct from ACME account keys, DNS-provider credentials and node-local management certificates. The exact issuance and renewal responsibility and distribution of issuance credentials remain OPEN; do not infer that every peer may renew every shared certificate or that every secret must replicate.
- The exact object/field inventory, local-value syntax and permitted overrides, serialization/version compatibility, secret transport/storage, authorization of secondary-originated edits, revision acknowledgment and pairing/reconnect contracts remain OPEN where material. Do not introduce a general override scripting engine or mandatory shared database.
- Example addresses, labels and UI layouts are not approved production defaults or final designs.
- No application code, production nodes, cluster roles, configuration, credentials, deployments or runtime tests have been changed.

#### Required verification

Qualify a real multi-node cluster with distinct network bindings, administrative accounts, trusted sources, database settings and firewall modes. Synchronize each approved shared object type, its references, necessary protected assets and credentials; verify independently rendered actual proxy/stream traffic, TLS and Access List enforcement. Test node-local values, independent health observations, locally derived firewall rules, rejected or failed activation, restart, disconnection, stale reconnect, both promotion types and reconciliation. Verify node-local account/secret isolation, trustworthy authorization of shared edits and protection of unrelated data. Record actual accepted revisions, effective per-node state, transport/security evidence and approved migration results. Do not treat database equality as evidence of correct synchronization.

### Q-041 — NPMX shared certificate issuance and renewal ownership

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Primary-coordinated certificate management with synchronized issuance credentials. The currently authorized primary coordinates shared certificate issuance and renewal, including authorized requests from connected secondaries. Synchronize necessary protected ACME account material and DNS-01 provider credentials to eligible paired nodes so deliberate temporary/permanent promotion can preserve issuance capability without ordinary credential re-entry. Ordinary secondaries do not independently issue or renew the same shared certificate. Account for actual HTTP-01 reachability, interrupted orders, competing authority, and independent per-node activation.
- B — Primary-coordinated certificate management with node-local issuance credentials. Synchronize issued certificate chains and keys but keep issuance credentials on the issuing node; a promoted node requires separately provisioned issuance credentials before it can issue or renew.
- C — Custom cluster certificate management requirements.

Advice presented: A supports the approved temporary and permanent promotion model without requiring routine credential re-entry during an outage. B reduces the number of nodes holding sensitive issuance credentials but may interrupt renewal capability after promotion. Both coordinate normal issuance through the active primary, preserve independent service operation and require actual ACME challenge and certificate activation qualification. Operator-confirmed isolation does not independently guarantee that an unreachable former primary cannot contact the issuer. The illustrated lifecycle was explanatory, not a final visual design.

#### Owner's verbatim answer

> Q-041 — My decision: Primary-coordinated certificate management with synchronized issuance credentials

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-035 | The currently authorized NPMX primary MUST coordinate issuance, manual renewal and automatic renewal of shared Let's Encrypt-managed certificates, including authorized requests initiated on any connected node. Ordinary secondaries MUST NOT independently issue or renew the same shared certificate. Imported certificate replacement MUST also respect approved shared configuration authority. | Use authorized ACME test infrastructure and a multi-node cluster; initiate issuance and manual renewal from each role, exercise scheduled renewal on multiple nodes, and inspect actual order activity, committed material and per-node status. Verify unauthorized or disconnected secondary requests do not become successful shared orders. |
| NPX-036 | NPMX MUST synchronize necessary shared ACME account material and DNS-01 provider credentials to eligible paired nodes through authenticated encrypted communication and protected persistence. Distribution MUST be limited to authorized shared-certificate issuance material and eligible peers, respecting the separate node-local account, session, recovery and infrastructure boundaries. Exact eligibility, key protection and credential lifecycle mechanisms remain OPEN. | Provision authorized test credentials, pair eligible nodes, inspect actual protected transport/storage and authorization boundaries, and verify required issuance capability without exposing secrets in ordinary readback, logs or diagnostics. Test ineligible/untrusted peers and credential changes. |
| NPX-037 | An explicitly temporarily or permanently promoted eligible secondary MUST be able to assume shared certificate issuance and renewal responsibility using synchronized issuance material without ordinary credential re-entry. Normal issuance authority MUST follow the approved active-primary transition, not merely the designated original primary's identity. Missing, stale, invalid or revoked credentials MUST be accurately reported rather than represented as ready. | Qualify reachable-primary handoff and administrator-confirmed emergency promotion; issue and renew using actual authorized test credentials on the promoted node, exercise missing/revoked material and verify readiness diagnostics and preservation of existing valid certificates. |
| NPX-038 | Successfully validated shared certificate chains, matching private keys and necessary metadata MUST be distributed and independently validated and activated on applicable referencing nodes through the approved revision and certificate lifecycle contracts. Each node MUST preserve its last known-good certificate material and active service configuration on failed issuance, transfer, validation or activation. | Issue, renew and import representative certificates; inspect actual presented certificates on compatible HTTP, redirect and terminated-stream listeners across nodes. Inject transfer and activation failures, restart and reconnect; verify actual per-node fingerprints, retained material and accurate activation status. |
| NPX-039 | Shared HTTP-01 validation MUST account for the actual Internet-facing ingress paths and eligible nodes that may receive ACME challenge requests. NPMX MUST coordinate the challenge lifecycle with the issuing primary and applicable ingress nodes, verify necessary reachability, and report inaccessible or incomplete challenge readiness without promising that all traffic reaches the primary. Exact challenge distribution/routing mechanism remains OPEN. | Exercise authorized ACME testing with challenge traffic reaching different applicable nodes, including a topology where public challenge traffic does not arrive at the primary. Verify correct challenge responses, bounded lifetime, cleanup, failure handling and no unrelated route disruption. |
| NPX-040 | Shared DNS-01 issuance and renewal MUST retain the approved broad provider qualification, least-privilege credential use where supported, propagation-aware validation and safe cleanup requirements. Credential rotation and changes MUST be coordinated and securely propagated to eligible nodes; missing or stale material MUST NOT be silently used as proof of readiness. Revoking peer access MUST prevent subsequent authorized credential distribution; do not claim revocation remotely erases previously copied secrets. | Qualify approved provider integrations using authorized zones and real ACME test orders, then exercise promotion, credential rotation, stale peers, revocation and challenge failure/cleanup. Inspect actual records, secret handling and readiness. Document the need to rotate affected provider/account credentials when trust in a former peer is lost. |
| NPX-041 | Issuance and renewal jobs MUST have durable coordination and recovery state sufficient to detect interrupted work, avoid unnecessary duplicate routine orders, handle retries safely and reconcile competing authority/order outcomes under the approved emergency-promotion policy. NPMX MUST NOT claim exactly-once external ACME operations or guaranteed prevention of orders from an incorrectly isolated former primary. | Interrupt issuance and renewal at representative order/challenge/distribution stages; restart and promote nodes; deliberately exercise incorrect emergency isolation on authorized test infrastructure. Verify bounded recovery, accurate status, preservation of usable material and explicit handling of competing results without silent overwrite or unnecessary repeated orders. |
| NPX-042 | Node-local management certificates and unrelated local issuance secrets MUST remain independent unless explicitly included in an authorized shared certificate reference. Shared certificate management MUST preserve independent traffic during primary outage and node-local administration, remain integrated with the single-container architecture, and introduce no additional CA, external certificate manager, mandatory shared database or permanent service. | Exercise distinct local management TLS alongside shared certificates, primary outage, synchronization, promotion and reconciliation. Verify local material and identities persist, surviving nodes continue presenting their installed valid certificates, and runtime inventory complies with prior requirements. |

#### Scope, restrictions and operational implications

- Option A is approved. Option B's node-local-only issuance credential model is not approved for shared managed certificates. Preserve CERT-001–015 and NPX-001–034, including Let's Encrypt scope, secure shared certificate material, node-local administration and deliberate leadership transitions.
- Sharing issuance credentials expands the trust boundary: eligible peers may hold material capable of requesting certificates or changing challenge DNS records. Secret distribution eligibility, protected storage, credential rotation and peer revocation require qualification. Peer removal alone cannot invalidate already copied secrets; affected credentials may need rotation.
- Node-local management certificate issuance remains independent where not explicitly shared. This decision does not authorize copying unrelated local secrets, administrative credentials or sessions.
- Exact eligible-peer policy, credential encryption/key lifecycle, cross-node authorization, ACME job/order persistence and recovery, challenge distribution, certificate conflict resolution, acknowledgment durability, rotation mechanics and migration remain OPEN where material. No ACME client dependency, protocol or external coordination infrastructure is selected.
- Operator-confirmed emergency isolation remains the approved promotion safeguard, with its stated limitation. Do not promise that a partitioned former primary is unable to contact Let's Encrypt or a DNS provider; distinguish normal coordination from uncertain concurrent authority.
- Live provider qualification still requires authorized test zones and credentials that have not been established for every provider. No application code, credentials, certificate orders, DNS records, production configuration, deployment or runtime test has been changed.

#### Required verification

Qualify shared certificate issuance, automatic/manual renewal, imported replacement, actual HTTP-01 multi-ingress challenge behavior and DNS-01 provider workflows using authorized test infrastructure. Exercise connected secondary-originated requests, ordinary secondary suppression of duplicate routine jobs, protected distribution, credential rotation, peer revocation, both promotion types, interrupted orders, competing authority and failed per-node activation. Verify actual served certificates, retained last known-good state, readiness reporting and independent local management TLS/traffic. Record actual ACME, DNS, transport, authorization and TLS evidence. Do not claim full provider compatibility, exactly-once external orders or guaranteed partition safety without evidence.

### Q-042 — NPMX secure pairing and reconnect

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Guided code-based pairing and persistent peer trust. Generate short-lived single-use enrollment material on the authorized primary; an authorized administrator on the joining node enters the reachable primary endpoint and enrollment code or equivalent pairing link. Verify intended primary trust, preview node identity, role and existing configuration, explicitly resolve existing local configuration, establish durable authenticated encrypted peer trust, automatically reconnect existing identities during ordinary interruptions, and provide distinct trust recovery, identity replacement and revocation workflows.
- B — Manual certificate-based enrollment, requiring operators to provision and verify trust material and explicitly configure endpoints and identities.
- C — Custom pairing and reconnection requirements.

Advice presented: A avoids requiring administrators to manually provision certificates and keys for ordinary enrollment. Enrollment codes do not replace persistent peer authentication or justify disabling TLS verification. Initial enrollment, normal reconnect, lost-trust recovery, peer replacement and promotion are distinct operations. Example code, address and UI were illustrative, not approved protocol values or final design.

#### Owner's verbatim answer

> Q-042 — My decision: Guided code-based pairing and persistent peer trust

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| NPX-043 | NPMX MUST provide guided code-based initial enrollment. An authorized administrator on the active primary MUST be able to create short-lived, single-use enrollment material, and an authorized administrator on the joining node MUST be able to provide the primary's reachable endpoint and code or equivalent pairing link without manually provisioning node certificates or keys. Expired, invalid, consumed and revoked enrollment material MUST be rejected. | Enroll nodes using the guided workflow; exercise unauthorized issuance, invalid and expired codes, concurrent redemption, replay and revocation. Verify successful enrollment consumes the material and that normal enrollment requires no manual certificate provisioning. |
| NPX-044 | Enrollment MUST authenticate the intended primary through an explicitly verified trust bootstrap before establishing persistent trust or transferring sensitive shared material. A pairing code MUST NOT be treated as sufficient justification to disable TLS verification or accept an arbitrary endpoint. The selected enrollment design MUST protect against unauthorized redemption, interception, impersonation and guessing, with actionable diagnostics and no ordinary logging of enrollment secrets. Exact bootstrap mechanism, code entropy, lifetime and abuse controls remain OPEN. | Exercise correct and impersonated endpoints, wrong trust material, intercepted/replayed enrollment attempts and repeated invalid attempts; verify secrets and configuration are not disclosed to unverified parties. Inspect actual transport and authentication evidence. |
| NPX-045 | Initial enrollment MUST preview the joining node's identity, intended role and relevant existing configuration, and require an explicit decision for existing configuration that conflicts with cluster state. Enrollment MUST NOT silently overwrite existing local services, infrastructure, administrative accounts, stable identities or roles. Preserve last known-good traffic configuration when initial synchronization or activation fails. | Join a fresh node and a node with existing configuration and conflicting shared objects; cancel enrollment and inject synchronization failures. Verify deliberate conflict handling, preserved local settings, effective traffic and no silent destructive overwrite. Exact initial adoption/merge workflow remains OPEN. |
| NPX-046 | Successful pairing MUST establish durable, node-specific authenticated peer trust for encrypted synchronization, including the approved shared service assets and issuance credentials. Peer identity MUST be stable independently of its network address, and ordinary synchronization MUST authenticate the peer and enforce the approved authority, revision and authorization contracts rather than reuse a one-time code as a permanent credential. | Verify real mutually authenticated peer communication, restart/recreate nodes with approved persistent storage, exercise stale/replayed requests and untrusted peers, and inspect secret storage and transfer boundaries. Exact authentication protocol and key lifecycle remain OPEN. |
| NPX-047 | Existing paired nodes MUST automatically attempt reconnection after ordinary disconnects and restarts using their durable identities and trust, without new enrollment, identity reset, duplicate peers or role changes. Support changed peer endpoints where the new address is known or securely updated; authenticate the existing peer independently of that address. MUST NOT claim automatic discovery of arbitrary new addresses. | Interrupt connections, restart both roles, change endpoints using the supported mechanism and reconnect; verify identity, trust, role, revision history, backoff/recovery and resumed synchronization without duplicate peers or unnecessary re-pairing. |
| NPX-048 | NPMX MUST offer distinct, explicitly authorized recovery operations for changed/lost trust and separately authorized replacement of an existing peer identity. Recovery of an existing identity MUST NOT be implemented as silent removal/re-enrollment under a new identity or automatic promotion. Where identity replacement is genuinely necessary, preserve or explicitly resolve existing configuration, roles and history and invalidate superseded trust. | Simulate lost or changed trust, damaged local identity material and deliberate replacement. Verify ordinary reconnect does not bypass verification, recovery preserves identity where possible, replacement is explicit, and superseded credentials cannot authorize subsequent synchronization. |
| NPX-049 | NPMX MUST support explicit peer revocation/removal, prevent future authorized synchronization and sensitive material distribution to revoked peers once revocation is effective at the enforcing nodes, and accurately report propagation uncertainty for disconnected nodes. Revocation MUST NOT imply remote deletion of secrets already copied or automatic data destruction on the removed node. Communicate necessary credential rotation where former-peer trust is lost. | Revoke a connected peer and a disconnected peer, attempt reconnect and replay using previous credentials, verify enforcement and propagation status, and exercise affected credential rotation. Confirm no claim of remote erasure or protection beyond actual revocation reachability. |
| NPX-050 | Pairing, reconnect, trust recovery, revocation and peer replacement MUST preserve the approved primary-coordinated editing, temporary/permanent promotion, reconciliation, node-local administration and independent runtime contracts. Pairing or reconnect MUST NOT itself grant primary authority, reassign roles or expose management endpoints to unauthorized networks. | Exercise enrollment and recovery across both promotion types, reconnect a former primary, test stale authority and unauthorized peer operations, and verify actual commit authority, local management protection and independent traffic. |
| NPX-051 | Approved legacy peer migration MUST preserve existing stable peer identities, roles and configuration where compatible. Incompatible legacy trust material MUST be identified and handled through an explicit verified recovery path rather than silently reset or create duplicate peers. Pairing and reconnect MUST remain within the one-container, practical-simplicity architecture without requiring external identity infrastructure. | Qualify representative legacy peers under the subsequently approved migration contract, including incompatible trust and changed endpoints; verify identities, role preservation and explicit recovery. Inspect runtime inventory and normal onboarding requirements for unapproved extra services. |

#### Scope, restrictions and operational implications

- Option A is approved. Routine manual certificate provisioning in option B is not required or approved as the normal enrollment workflow. Preserve NPX-001–042, LOCK-005 and GOV-002.
- Single-use enrollment material, persistent authentication credentials, identity and endpoint are distinct. The example six-digit code and example port do not establish code entropy, format, endpoint or lifetime requirements.
- The actual authenticated trust bootstrap, peer identity/key format, key rotation, endpoint/port and firewall integration, retry/backoff, safe endpoint updates, revocation propagation, enrollment abuse prevention, legacy trust migration and initial configuration adoption rules remain OPEN where material. Do not infer approval of automatic peer discovery, a specific TLS/PAKE protocol, external CA, new runtime dependency, or an Internet-exposed Admin interface.
- Trusted peer revocation cannot erase previously synchronized issuance credentials or independently fence disconnected nodes. Preserve the approved emergency-promotion limitations and credential rotation obligations.
- No application code, live cluster pairing, credentials, node identity, role, deployment or runtime test has been changed.

#### Required verification

Qualify guided initial enrollment, intended-peer verification and durable authenticated encrypted synchronization using real multiple-node fixtures. Test expired, guessed, revoked, replayed and concurrently redeemed enrollment material, impersonated endpoints, existing configuration conflicts, cancellation and failed initial activation. Exercise restart, interruption, changed endpoints, stale reconnect, lost trust, explicit recovery and replacement, revocation and credential rotation. Verify stable identities, roles, revision history, authorization, shared secret boundaries and real independent traffic. Qualify both promotion types and approved legacy migration without resetting peer identities. Record actual authentication, transport, state and runtime evidence.

### Q-043 — Database engine and deployment scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Embedded SQLite only, with supported legacy imports.
- B — SQLite with optional MySQL/MariaDB support: embedded SQLite by default, optional operator-provided external MySQL or MariaDB, guided configuration, connection validation, protected credentials, schema lifecycle and supported migration between approved engines. Maintain node-local state isolation and the approved NPMX logical synchronization model.
- C — SQLite, MySQL/MariaDB and PostgreSQL support, including qualification of all supported engines.
- D — Custom database requirements.

Advice presented: B preserves familiar external database flexibility and legacy compatibility while retaining the simple standalone SQLite default. Supporting another engine increases the schema, transaction, migration and qualification matrix. An operator-provided database is distinct from requiring a separate application container. A common external database server is distinct from a shared schema; neither direct shared-table writes nor a replacement of NPMX synchronization was implied.

#### Owner's verbatim answer

> Q-043 — My decision: SQLite with optional MySQL/MariaDB support

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DB-001 | NPMi MUST ship with embedded SQLite as its default persistent database engine. Ordinary standalone and NPMX installations MUST operate without an external database, separate mandatory database container or source compilation. SQLite data MUST use the approved persistent storage contract rather than ephemeral container state. | Deploy the prebuilt application with default configuration and each approved storage method; exercise real persistent CRUD, restart, recreation, schema upgrade and multiple independently serving NPMX nodes without an external database. |
| DB-002 | NPMi MUST support elective operation using an operator-provided external MySQL or MariaDB server. Both engines MUST be explicitly qualified rather than assuming that compatibility with one establishes compatibility with the other. NPMi MUST NOT require deployment or administration of a separate database container as a condition of ordinary installation. Exact supported server versions remain OPEN. | Connect to real supported MySQL and MariaDB instances, qualify schema creation/upgrades, transactions, representative data types and complete approved application workflows; verify SQLite-only operation remains available. |
| DB-003 | NPMi MUST provide a straightforward guided database configuration workflow with connection parameters, protected credentials, connection and schema compatibility checks, actionable diagnostics and appropriate transport security for external connections. Existing database settings MUST remain node-local under NPX-027. | Configure each approved engine through the supported installer/management workflow; test valid and invalid endpoints, credentials, database permissions, certificate/trust failures and unavailable servers. Verify secret redaction, persistence and no synchronization of node-local connection settings. Exact external TLS policy and bootstrap/configuration sequence remain OPEN. |
| DB-004 | Approved database engines MUST support equivalent approved product behavior, including consistent schema lifecycle, referential integrity, atomic transaction boundaries, durable accepted changes, concurrency handling and recovery. Engine-specific behavior MUST be deliberately qualified; do not rely on nominal SQL or driver compatibility. | Execute the same representative functional and failure tests against real SQLite, MySQL and MariaDB databases. Exercise concurrent submissions, interrupted transactions, uniqueness and referential constraints, restart and failed schema upgrades. Inspect durable state and actual effective configuration. |
| DB-005 | NPMi MUST support deliberate data migration between the approved database engines using a validated, recoverable workflow. Preserve approved configuration, stable object and peer identities, roles, necessary credentials, references and applicable node-local data. Failed migration MUST NOT silently switch engines, destroy the source, reset identities or report success before destination data and activation are verified. Exact supported migration directions, maintenance window and verification procedure remain OPEN. | Qualify the subsequently approved source/destination combinations using realistic fixtures; compare records, references, identities, protected material and actual service behavior. Inject connection loss, invalid schema, partial transfer and failed activation; verify source preservation and recoverability. |
| DB-006 | NPMi MUST preserve the approved logical primary-coordinated NPMX authority and synchronization contract regardless of database engine. Node-local administrative, infrastructure and runtime state MUST remain isolated. External database support MUST NOT by itself authorize multiple nodes directly writing the same shared tables or bypassing primary-coordinated commits. The supported external database topology remains OPEN in Q-044. | Exercise NPMX with approved database combinations, including edits from secondary nodes, partition, promotion, reconciliation and node-local data isolation. Verify coherent authoritative revisions and independent active configurations; inspect actual database access and reject unsupported sharing arrangements. |
| DB-007 | Database connection failure, corruption or unavailability MUST be accurately reported. The application MUST preserve last known-good active NGINX configuration and independent proxy/stream service operation to the extent their required runtime assets remain available. Database-dependent administration MUST fail safely with actionable status rather than accept uncommitted edits, initialize an unintended empty database or silently switch to SQLite. | Interrupt or remove an external database connection and inject local database errors during reads, writes and restart. Verify actual existing traffic, retained configuration and protected assets, accurate degraded status, failed-write handling and recovery. Qualify the management recovery surface and distinguish runtime continuity from full administrative availability. |
| DB-008 | Each approved engine MUST integrate with the subsequently approved backup/restore, retention, security, migration and update contracts. Database credentials, private keys and sensitive data MUST respect the approved persistence and authorization architecture; backup and migration mechanisms MUST NOT expose secrets through ordinary logs or diagnostics. | Qualify real consistent backups and restoration for each engine under the approved contract, including failure recovery, schema compatibility, protected material, stable identities and actual resumed service operation. |
| DB-009 | Database implementation MUST remain within GOV-002, the shared-codebase Go architecture and the single-container application requirement. PostgreSQL runtime support, a mandatory external database, a particular ORM/driver, automatic database failover and a shared-schema cluster architecture are not authorized by this decision. | Review implementation and dependency inventory, actual installation artifacts and engine support documentation. Qualify all advertised engines on applicable supported architectures and document unresolved compatibility constraints. |

#### Scope, restrictions and operational implications

- Option B is approved. SQLite remains the default; MySQL and MariaDB are optional supported external engines. PostgreSQL runtime support from option C is not approved. Supported legacy import is distinct from runtime engine support.
- The single-container requirement applies to the NPMi application. An operator choosing an external database may use existing independently managed database infrastructure; NPMi does not automatically deploy another database service.
- Keep node-local database settings and data boundaries intact under NPX-026–034. Existing approved logical replication, primary coordination and temporary/permanent promotion remain binding. Do not infer approval for multiple nodes sharing one database schema, or mandatory homogeneous database engines throughout a cluster.
- Exact supported engine versions, SQLite implementation and architecture compatibility, external database drivers/dependencies, database TLS policy, schema permissions, transaction and durability mechanisms, migration directions and downtime, external database topology, backup/restore and failure-recovery details remain OPEN where material. No dependency or exact API has been selected or verified by this decision.
- An external database is an additional operational dependency for database-backed administration. Existing independently rendered proxy traffic should survive database failure where required runtime assets remain available; do not claim unrestricted administrative operation without its database.
- No application code, database schema, credentials, production data, deployment, release artifact or runtime test has been changed.

#### Required verification

Qualify actual embedded SQLite, MySQL and MariaDB operation using prebuilt application artifacts on applicable supported architectures. Exercise persistent data, schema creation/upgrades, transactions, authorization, concurrent edits, restart/recreation, interrupted database operations, protected credentials and external connection security. Qualify the approved migration directions and backup/restore contract with representative fixtures and failure injection. Verify NPMX coordination, stable identities, isolated local settings and real per-node traffic, including database outages and recovery. Record actual engine/version, transaction, data integrity and runtime evidence. Do not claim PostgreSQL support or database-engine qualification based solely on SQL generation or mocks.

### Q-044 — NPMX external database topology

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Independent databases per node, including common external database servers. Each node uses its own SQLite database or logically isolated MySQL/MariaDB database/schema with appropriately scoped credentials. NPMX uses logical synchronization regardless of engine. Permit compatible mixed-engine nodes subject to qualification. A common external database server is permitted but is a shared availability dependency.
- B — Independent databases with optional shared MySQL/MariaDB cluster database. All of A plus a shared logical database for shared service records, requiring separate local stores and coordinated shared persistence, authority and recovery.
- C — Custom database architecture.

Advice presented: A satisfies the approved primary-coordinated synchronization model without adding a second shared-storage topology. Centralized hosting of separate databases remains available. Loss of a common external database server can affect database-dependent administration on multiple nodes simultaneously; it does not imply independently available databases. The architecture illustrations were explanatory and did not establish a specific schema, database name, engine version or final UI.

#### Owner's verbatim answer

> Q-044 — My decision: Independent databases per node, including common external database servers

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DB-010 | Every NPMX node MUST maintain its own logically independent persistent database, using embedded SQLite by default or an approved optional MySQL/MariaDB database. No two NPMX nodes may directly share the same logical database/schema. Each node's database MUST preserve its own identity, local settings, administration and applicable runtime state alongside its local copy of synchronized service configuration. | Establish multiple nodes with separate SQLite databases and separate external databases; inspect actual storage boundaries, create different local users/settings and synchronize shared services. Verify node-local isolation and real per-node proxy behavior. |
| DB-011 | Multiple NPMX nodes MUST be permitted to use a common operator-provided MySQL/MariaDB server provided each uses a separate logical database/schema and appropriately scoped credentials. Database configuration MUST validate or otherwise establish the required node ownership and isolation; accidental reuse of another node's logical database MUST NOT silently adopt, overwrite or reset that node's identity or data. Exact ownership detection and provisioning workflow remain OPEN. | Configure separate databases on one real server using scoped credentials; verify successful independent operation, rejection of unauthorized cross-database access and safe handling of accidental duplicate database selection. Verify existing records remain intact. |
| DB-012 | Compatible mixed-engine NPMX nodes MUST be supported subject to actual qualification. Logical synchronization MUST NOT depend on homogeneous database engines, replication of SQL statements, copying SQLite files, or direct database access by a peer. Preserve primary-coordinated shared editing, revision tracking, independent validation and activation. | Qualify a cluster containing SQLite, MySQL and MariaDB nodes using real databases and traffic. Submit shared changes from each connected role, exercise creation/edit/deletion, and compare logical records and actual active configuration rather than physical database equivalence. |
| DB-013 | Independent database ownership MUST survive ordinary synchronization, restart, temporary/permanent promotion, original-primary reconciliation, reconnect and supported migration. Promotion MUST NOT require changing a node's database connection to the former primary's database or copying the former primary's complete database. Preserve accepted revisions, identities and local administrative and infrastructure settings. | Exercise both promotion types and reconciliation across independent and mixed-engine nodes, including nodes hosted on one external database server. Verify actual commit authority, accepted changes, local settings, stable identities and retained traffic. |
| DB-014 | NPMi MUST accurately report local database availability and distinguish independent logical storage from independent infrastructure availability. Failure of a common external server may affect multiple nodes; database-dependent writes MUST fail safely without unapproved fallback, while last known-good proxy/stream operation MUST be preserved to the extent required runtime assets remain available under DB-007. | Interrupt a single node's database access and separately stop a common external server. Observe actual surviving traffic, per-node management status, rejected writes and recovery after reconnection. Verify no silent SQLite fallback, database takeover or misleading availability claim. |
| DB-015 | Backup, restore and supported database migration MUST preserve each node's logical database ownership, shared/local data boundaries, stable identities and NPMX authority history. A restored or copied database MUST NOT silently create a duplicate active peer or grant stale primary authority. Recovery of an existing identity and creation of a new node MUST remain distinct operations under the approved pairing and promotion contracts. | Exercise the subsequently approved backup/restore and migration workflows with representative cluster databases, stale backups and an already active identity. Verify explicit recovery handling, no silent duplicate peer, protected data and correct effective configuration. |
| DB-016 | NPMX MUST NOT implement a shared logical cluster database mode, mandatory external database, automatic database failover, external coordination service or additional mandatory application container under this decision. Preserve the approved independent-database architecture and GOV-002. | Review actual deployment artifacts, supported database topology, runtime dependencies and synchronization implementation. Verify ordinary standalone and clustered SQLite operation and optional isolated external databases without unapproved infrastructure. |

#### Scope, restrictions and operational implications

- Option A is approved. The optional shared logical cluster database mode in option B is not approved. Preserve DB-001–009, NPX-001–051 and all previously approved deployment and persistence constraints.
- Separate logical databases on a common MySQL/MariaDB server are supported; two active NPMX nodes sharing one logical schema are not. This does not authorize a mandatory database server, direct cross-node SQL replication or synchronized local administrative accounts.
- Mixed-engine support must be demonstrated through the actual logical synchronization and activation contract. No particular database driver, ORM, engine version, schema naming convention, identity marker or ownership check is selected.
- Common external hosting creates a common infrastructure failure dependency. NPMi must distinguish independently rendered proxy runtime from database-backed administrative availability.
- Exact engine versions, permissions, database TLS, migration directions and maintenance requirements, ownership validation, backup/restore mechanics and identity recovery safeguards remain OPEN where material.
- No application code, database, credentials, production configuration, deployment or runtime test has been changed.

#### Required verification

Qualify multiple independently stored NPMX nodes using real SQLite, MySQL and MariaDB databases, including mixed engines and separate logical databases on one external server. Exercise shared edits from every connected role, local account and setting isolation, accidental database reuse, scoped credentials, restart, disconnect, stale reconnect, temporary/permanent promotion and reconciliation. Test local and common-server outages, durable accepted changes, per-node activation and actual proxy/stream traffic. Qualify approved backup/restore and cross-engine migration without duplicate active identities or stale authority. Record actual database isolation, revision, authorization, failure and runtime evidence.

### Q-045 — Backup and disaster recovery scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Configuration portability backups only: manual and scheduled encrypted logical service configuration exports, including necessary certificate and issuance material, Access Lists and custom assets, configurable retention, inspection and validated restore. Exclude full node disaster recovery, local administrative credential stores, persistent peer authentication identity material and runtime histories.
- B — Configuration backups and full node disaster recovery: retain portable encrypted configuration exports and provide encrypted full recovery archives covering persistent database contents, configuration, certificates/private keys, necessary credentials, custom assets, node-local accounts and infrastructure settings, persistent NPMX identity/trust and authority/revision state and applicable retained persistent histories. Exclude transient processes, live connections, container images and unrelated host files. Provide manual/scheduled backups, configurable retention, inspection/validation and guided recoverable restore; distinguish existing-node recovery from new-node configuration import.
- C — Custom backup and recovery requirements.

Advice presented: B protects the persistent state required to recover an existing NPMX node, rather than merely recreate its services. Use a single integrated backup facility with two clearly defined archive types. Full recovery must remain possible when the original server is lost, using independently recoverable encryption material. An older backup cannot recover changes that were never backed up or retained by peers. The displayed daily 2:00 AM schedule and 14-backup retention were illustrative, not approved defaults.

#### Owner's verbatim answer

> Q-045 — My decision: Configuration backups and full node disaster recovery

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DB-017 | NPMi MUST provide two clearly distinguishable encrypted backup types within a single integrated facility: portable service configuration backup and full node disaster recovery backup. Each MUST have an explicit data inventory and purpose; the interface MUST NOT misrepresent a configuration export as sufficient for complete node recovery. | Create, inspect and restore both archive types; compare actual archive inventories and recovery capabilities against the approved shared/local boundaries. Verify correct labels and documentation. |
| DB-018 | Portable configuration backups MUST contain logical service definitions and their references, necessary certificate chains/private keys and issuance credentials, reusable Access Lists and necessary credentials, custom error/Default Site pages and required assets. They MUST exclude node-local administrative credential stores, peer authentication identities, runtime histories and unrelated node-local state. Import MUST preserve the destination's identity and applicable local infrastructure; conflicting existing configuration MUST be explicitly resolved rather than silently overwritten. | Export a representative configured node and import into a fresh compatible installation and an installation with existing services. Verify actual proxy/stream/TLS/access behavior, reference integrity, absence of excluded data, explicit conflict handling and preserved destination identity/settings. |
| DB-019 | Full node disaster recovery archives MUST cover persistent database contents, configuration, necessary credentials and certificate material, custom assets, node-local accounts and infrastructure settings, persistent NPMX identity/trust and authority/revision state, and applicable retained persistent history. They MUST capture the data required to recover the same failed node onto a fresh compatible installation, including supported externally hosted database contents. Transient processes, live network connections, container images and unrelated host files MUST NOT be represented as included recovery state. | Produce archives for actual SQLite, MySQL and MariaDB installations with representative shared/local records, certificates, logs/analytics, peer trust and revision history; recover onto fresh compatible environments. Verify recovered records, authentication, TLS, actual traffic, identity and applicable cluster state. |
| DB-020 | Both archive types MUST use authenticated encryption and an independently recoverable key strategy suitable for complete loss of the original node. Unauthorized access, incorrect credentials or recovery material, corruption and archive tampering MUST NOT lead to disclosure or unsafe restoration. Secrets and decrypted payloads MUST NOT appear in ordinary logs, diagnostics or unprotected temporary artifacts. Exact format, cryptographic implementation and recovery-key lifecycle remain OPEN. | Recover a backup with the original node and its storage unavailable using only the authorized independent recovery material and compatible installation; exercise incorrect keys, tampering, truncation and unauthorized access. Inspect actual encryption, access boundaries and temporary artifact handling. |
| DB-021 | Both backup types MUST support manual and scheduled creation, configurable retention, inspection and validation before restoration. Backup status MUST distinguish successful, incomplete, failed and retained archives; failed or interrupted creation MUST NOT be advertised as a verified recovery point or cause deletion of the last usable backup through retention processing. Exact schedule defaults, destination policies and retention mechanics remain OPEN. | Run manual and scheduled backups, exercise concurrent changes, restart, unavailable storage, insufficient space, interrupted creation and retention boundaries; inspect archive integrity, status and retained usable recovery points. |
| DB-022 | Backup creation MUST produce a consistent recoverable view of the approved data scope across supported database engines and necessary persistent assets, including coherent configuration references and NPMX revision/authority state. NPMi MUST NOT claim that copying an active database or independent files without appropriate consistency guarantees creates a usable full backup. Exact capture and consistency mechanism remains OPEN. | Perform backup during representative concurrent configuration/database and certificate changes on actual supported engines, then restore and compare logical state, references, keys, revisions and effective traffic. Inject interruptions and verify unusable archives are rejected. |
| DB-023 | Restoration MUST use a guided, explicitly authorized, validated and recoverable workflow. Inspect archive scope, compatibility and intended destination before activation; preserve or recover the destination's existing usable configuration if restoration fails. MUST NOT silently replace a database, reset unrelated credentials, overwrite unrelated firewall rules or claim success without validating restored data and effective application state. Exact staging, downtime, cross-engine compatibility and rollback mechanics remain OPEN. | Restore into fresh and existing compatible environments; exercise invalid/incompatible archives, interrupted transfer, failed database restore and failed activation. Verify actual restored state, preserved or recovered destination state, unrelated host services and actionable diagnostics. |
| DB-024 | Full recovery of the same failed NPMX node MUST remain distinct from importing portable configuration into a new independent node. Preserve stable peer identity and applicable local trust/role/history when authorized and compatible, but MUST NOT silently clone an active identity, grant authority based solely on a stale backup, reverse a permanent promotion or overwrite newer accepted shared revisions. Reconnect and reconciliation MUST respect the approved authority, recovery and revocation contracts. | Restore a lost secondary and former/current primary, including stale backups, an already active identity, a revoked peer and post-promotion state. Verify controlled recovery, rejection or explicit resolution of stale authority/trust, preservation of accepted changes and actual per-node traffic. |
| DB-025 | Recovery reporting MUST distinguish what is present in a verified archive from changes made afterward and data recoverable only from other sources. No guarantee of zero data loss, continuous replication, external database HA or automatic failover is implied. Recovery MUST preserve independent local administration and the approved deployment topology to the extent the actual recovered state and infrastructure permit. | Recover an older backup with newer peer revisions and independent local changes; verify explicit reporting and approved reconciliation of available newer changes, no invented restoration of missing records, and actual recovered runtime behavior. |
| DB-026 | The backup/restore facility MUST remain integrated in the approved single-container Go application and work with SQLite and optional MySQL/MariaDB. No mandatory external backup agent, cloud provider, extra container or arbitrary host-wide backup capability is authorized. | Inspect deployment/dependency inventory; create and restore both archive types in supported storage/engine environments without unapproved services. Qualify actual recovery on applicable supported platforms. |

#### Scope, restrictions and operational implications

- Option B is approved: both portable configuration and full node recovery archives are required. Option A alone is insufficient. Preserve DB-001–016, NPX-001–051, certificate/secret handling, firewall scope and prior migration/recovery constraints.
- Full recovery covers NPMi-owned persistent state, not the entire host, external database server administration, container images or external network infrastructure. Restoring infrastructure settings does not authorize overwriting unrelated host firewall rules or silently applying an incompatible network configuration.
- Both archive types contain sensitive material and require encryption. A portable configuration export containing issuance credentials is not a public or harmless configuration template.
- Exact backup destinations and export/import mechanisms, recovery-key provisioning/storage/rotation, automated backup credential lifecycle, archive format, consistency strategy, schedule/retention defaults, retention limits, cross-engine restoration and supported version compatibility remain OPEN where material. Q-046 addresses storage destination and independently recoverable key responsibility.
- Recovery of an older archive cannot reconstruct absent changes; use the approved NPMX reconciliation policy where newer revisions are available. No new automatic promotion, peer cloning or unapproved shared database mode is authorized.
- No application code, production data, credentials, backup archive, deployment or runtime test has been changed.

#### Required verification

Qualify real backup creation and restoration of both approved types across SQLite, MySQL and MariaDB, including concurrent writes, certificate changes, scheduled execution, retention, corruption, tampering, wrong keys, interrupted operations and failed activation. Recover a failed node onto a fresh compatible installation without relying on the lost node's storage. Verify actual authentication, service configuration, certificates, shared/local records, peer identity, authority history and retained persistent history as applicable. Test existing-node restore versus portable import, stale primary recovery, duplicate identity prevention and reconciliation. Record actual data consistency, cryptographic protection, runtime recovery and known recovery-point limitations.

### Q-046 — Backup destinations and recovery-key responsibility

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Local and mounted backup destinations with independent recovery material. Store manual and scheduled encrypted archives in authorized persistent directories, including operator-mounted storage where qualified. Support encrypted browser download and upload/import, independently retained recovery material and unattended scheduled creation without repeated interactive key entry. Distinguish local storage from verified off-host recoverability. Do not manage network mounts or remote storage services.
- B — Local, mounted and native remote backup integrations. All of A plus direct remote storage protocol/provider integrations, such as SFTP or S3-compatible object storage, subject to separate approval and qualification.
- C — Custom backup storage requirements.

Advice presented: A supports practical off-server backup through existing mounted storage without creating a storage integration platform. Both encrypted archives and the independently retained recovery material must survive loss of the original server. Native remote integrations would introduce protocol, authentication, retry, retention and qualification complexity. The illustrated storage flow was explanatory, not an approved final UI or cryptographic construction.

#### Owner's verbatim answer

> Q-046 — My decision: Local and mounted backup destinations with independent recovery material

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| DB-027 | Both approved encrypted backup types MUST support manual and scheduled creation in a configurable, authorized persistent backup directory. The ordinary local destination MUST use the approved persistent storage contract. Administrators MUST be able to configure an authorized writable operator-mounted destination, including externally mounted network storage where qualified, without requiring a native remote storage connector. | Create both archive types in the local persistent directory and representative authorized mounted destinations using the approved deployment methods; restart/recreate the application, inspect actual files, and restore verified archives. |
| DB-028 | NPMi MUST support authorized browser download of encrypted archives and upload/import or selection of an existing encrypted archive for inspection and guided restore. Access MUST be protected by the approved administrative authorization boundary. Validate archive identity, integrity, compatibility and recovery material before activation; MUST NOT silently export plaintext secrets or expose an arbitrary file download/read capability. | Download and import both archive types on compatible nodes; exercise unauthorized requests, malformed/truncated archives, wrong recovery material and attempts to access unrelated paths. Verify actual archive encryption, access controls and restored service behavior. |
| DB-029 | NPMi MUST provide guided setup and export or equivalent provisioning of independently retained recovery material usable after complete loss of the original node and its storage. Administrators MUST be clearly informed that recovery requires both a surviving encrypted archive and its corresponding recovery material. Recovery MUST NOT depend exclusively on an encryption key, credential or service available only on the lost node. | Destroy the disposable source installation and its local key storage after retaining an encrypted archive and authorized independent recovery material; restore onto a fresh compatible installation and verify recovered data, credentials, identity where applicable and actual traffic. Test missing and incorrect recovery material. |
| DB-030 | Automated scheduled backups MUST operate without repeated interactive key entry while protecting locally retained material necessary for archive encryption. Key setup, access, retention and rotation MUST preserve the recoverability of retained archives or explicitly identify any archive whose necessary recovery material is unavailable. MUST NOT silently fall back to plaintext, expose keys in ordinary logs or claim that encryption can be bypassed after key loss. Exact key representation, authenticated-encryption construction and key lifecycle remain OPEN. | Run unattended backups through restart, key lifecycle changes and unavailable key material; restore retained archives using their corresponding recovery material and verify failure diagnostics, protected key handling and absence of plaintext fallback. |
| DB-031 | Backup destination handling MUST enforce authorized path boundaries and detect applicable destination unavailability, permission and capacity errors, interrupted writes and loss of configured mounted storage. MUST NOT silently redirect a failed off-host backup into local storage while reporting success at the configured destination. Failed or incomplete archives MUST NOT trigger unsafe retention deletion of the last usable recovery point. Exact mount-availability evidence and atomic persistence mechanism remain OPEN. | Exercise missing/unmounted destinations, read-only storage, permission denial, insufficient capacity, interrupted writes and retention boundaries. Verify actual destination files, archive validation, error reporting, bounded cleanup and preservation of usable backups; qualify the intended storage semantics rather than assuming every filesystem behaves identically. |
| DB-032 | Backup management MUST distinguish local-only storage, configured mounted destinations, successful verified archive creation and independently demonstrated off-host recovery. The existence of a local file or a directory configured as a network mount MUST NOT by itself be represented as proven off-host disaster recovery. Retention MUST remain configurable and scoped to authorized NPMi-owned backup archives. | Compare UI/API status with actual storage availability, archive integrity and recovery evidence. Exercise manual download, mounted storage loss and scheduled retention; verify no unrelated files are deleted and no misleading off-site recovery claim is made. |
| DB-033 | NPMi MUST NOT configure or manage host network mounts, remote storage services, native SFTP/S3/cloud backup connectors or arbitrary host filesystem backup under this decision. Operator-mounted destinations remain operator-managed infrastructure. The approved integrated backup/restore facility MUST require no mandatory external backup agent, extra application container or remote service. | Inspect deployment, configuration and runtime inventory; demonstrate local and mounted backups and complete recovery without unapproved connectors, mount-management privileges or separate services. Verify unrelated host files and configuration remain untouched. |

#### Scope, restrictions and operational implications

- Option A is approved. Direct native remote backup integrations in option B are not approved. Preserve DB-001–026, the approved persistent storage and single-container contracts, and NPMX identity and authority recovery requirements.
- Operator-mounted storage can provide off-host backup retention, but the operator is responsible for configuring the mount and retaining independently accessible recovery material. A local-only archive and key may both be lost in a server failure.
- Encryption and independently recoverable key material are mandatory for both backup types. No particular key format, passphrase derivation mechanism, encryption library or key storage mechanism is selected.
- Exact authorized destination paths, mount detection, filesystem consistency/atomicity, backup format, key setup/rotation/recovery, schedule/retention defaults and limits, cross-engine restore compatibility and recovery implementation remain OPEN where material. Resolve these in the approved implementation design; do not silently introduce remote connectors or arbitrary host access.
- No application code, backup files, recovery keys, storage mounts, production data, deployments or runtime tests have been changed.

#### Required verification

Qualify manual and unattended encrypted backups of both approved types across supported database engines and local/mounted destinations. Exercise browser download/import, independent key recovery, wrong or unavailable keys, unauthorized paths, destination loss, permission and capacity errors, interruption and retention. Restore onto a fresh compatible installation after complete disposable source-node loss using only independently retained archive and recovery material. Verify actual recoverable data, identity/authority handling, credentials, certificates and proxy traffic; distinguish local archive validation from demonstrated off-host recovery. Record actual storage, cryptographic, authorization and restore evidence.

### Q-047 — Analytics Center and traffic history scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option B with binding low-resource operation requirement.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Essential traffic analytics only: node-local dashboard, per-service HTTP and applicable TCP/UDP statistics, recent activity and historical aggregate trends, filtering and configurable aggregate retention. No searchable individual request/connection history or persistent IP/user-agent directories.
- B — Practical full Analytics Center with detailed history: all of A plus searchable individual request and applicable connection/session history, observed client IP and user-agent directories, per-service live/recent traffic, latency distributions/percentiles where supported, errors and security/access-denial views, and authorized filtered exports. Retain useful sanitized metadata, exclude sensitive request/response content, provide independently configurable bounded history and aggregate retention, bounded queries and ingestion, and preserve independent proxy operation. Node-local analytics without mandatory external services.
- C — Custom analytics requirements.

Advice presented: B provides useful troubleshooting capability if resource usage is explicitly bounded. The previous memory-consumption problem must be addressed by measurable qualification, not by silently removing functionality or deploying an external analytics stack. The displayed analytics interface and synthetic traffic figures were illustrative, not approved final page designs, traffic targets or performance measurements.

#### Owner's verbatim answer

> Q-047 — My decision: Practical full Analytics Center with detailed history
> Additional binding requirements: detailed but not to the point where it fucks with the system. I want it to be able to easily run on a pi zero, or other low impact system.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| AN-001 | NPMi MUST provide an integrated node-local Analytics Center with overall and per-service HTTP request volumes, response status/error breakdowns, measured traffic bytes, response latency summaries and historical trends, plus applicable TCP/UDP stream connection/session and traffic statistics. Include current/recent activity and service/time-range filtering. Define metric semantics and distinguish measured, estimated and unavailable data. MUST NOT invent HTTP attributes for streams or imply that UDP is connection-oriented. | Generate controlled real HTTP/HTTPS, TCP and UDP traffic with independently known counts, timing, byte totals and errors; compare recorded and displayed data, time ranges and service attribution to reference observations. Verify documented protocol-specific semantics. |
| AN-002 | The Analytics Center MUST provide searchable, filterable individual HTTP request and applicable stream connection/session history, observed client IP and user-agent directories, and per-service live/recent traffic. Queries MUST be bounded and paginated and MUST NOT require loading an entire history or directory into application memory. | Generate representative large histories and high-cardinality client/UA data; exercise filters, search, pagination and live views with known matching records. Measure actual memory, query cost and response behavior as history grows. |
| AN-003 | NPMi MUST expose latency distributions/percentiles where supported, errors, security/access-denial views and authorized filtered exports. Percentiles and counts MUST have documented measurement and aggregation semantics; approximations, sampling and incomplete collection MUST be identified rather than presented as exact. Export work MUST remain bounded and respect the same authorization and sanitization rules as interactive views. | Use controlled latency distributions, response/error patterns and access-denial events; compare results to independent reference calculations under the approved accuracy contract. Test large exports, cancellation, denied access, incomplete collection and concurrent interactive use; measure resource usage. |
| AN-004 | Routine analytics MUST capture only necessary structured metadata, such as timestamp, service identity, trusted client address, HTTP method, sanitized request path, status, measured bytes and duration where available. Stream analytics MUST use applicable transport/session attributes. Client metadata MUST respect approved trusted-source handling and MUST NOT imply verified human identity. Routine analytics MUST NOT retain request/response bodies, authorization headers, cookies, credentials or raw query-string secrets. Sanitize retained fields and protect against untrusted input and excessive field size. Exact field and redaction policy remains OPEN. | Send controlled requests containing sensitive values, spoofed forwarding headers, malformed metadata and oversized fields. Inspect actual persistent analytics records, indexes, exports and diagnostics; verify excluded secrets are not captured, trusted addresses are correctly attributed and unsafe input is bounded. |
| AN-005 | Detailed history and aggregate statistics MUST have independently configurable bounded retention. Ingestion, pending work, caches, directory cardinality, query execution and exports MUST have explicit resource limits; analytics MUST NOT grow memory or persistent storage without an enforceable bound. Exact defaults, storage accounting, aggregation resolution and resource limits remain OPEN. | Sustain representative traffic beyond configured retention and resource boundaries, including burst traffic and high-cardinality inputs. Measure memory, disk use, database/index growth and pending work over time. Verify actual limit enforcement, retention and accurate reporting rather than merely checking configuration values. |
| AN-006 | Analytics processing MUST NOT be a prerequisite for accepting or forwarding proxy/stream traffic. Analytics overload, unavailable storage, failed ingestion, slow queries, retention work and large exports MUST be handled without materially compromising proxy availability, latency or throughput within the approved operating envelope. Under resource pressure, prioritize proxy operation, bound analytics work, and accurately report delayed, reduced or lost analytics information. Exact overload/degradation policy remains OPEN in Q-048. | Compare real proxy traffic with analytics enabled and disabled under idle, sustained, burst and resource-constrained workloads. Inject analytics storage and processing failures, concurrent queries and retention work; record actual proxy availability, latency, throughput, resource consumption and completeness reporting against subsequently approved numerical budgets. |
| AN-007 | Low-resource operation is a binding whole-application design requirement, including the complete approved Analytics Center. NPMi MUST be deliberately optimized for Raspberry Pi Zero-class or similarly low-impact systems, not merely for large servers. Use bounded working sets, efficient persistence and restrained background processing; retain the approved detailed analytics functionality without unapproved permanent auxiliary processes/services or mandatory external analytics infrastructure. Identify exact reference hardware, supported architecture, operating system, workload and limits before qualification. | Perform real sustained runtime qualification of the complete prebuilt application on an explicitly approved low-resource reference system, including live HTTP/HTTPS and stream traffic, detailed analytics ingestion, queries, exports, retention, configuration changes and background work. Measure total application/container memory, CPU, persistent storage growth, throughput, latency and stability. Verify approved limits and absence of unbounded growth or analytics-induced service failure. Do not substitute desktop-only testing, an architecture build, idle startup or emulation for native hardware evidence. |
| AN-008 | NPMi MUST provide useful detailed analytics within the low-resource operating envelope without silently removing approved views, changing measurement semantics or disabling collection simply because a node has limited hardware. Resource-pressure behavior and any configurable collection reductions MUST be explicit, bounded and accurately communicated. Do not promise unlimited full-fidelity retention at arbitrary traffic rates. The material policy for resource profiles and controlled degradation remains OPEN in Q-048. | Exercise the subsequently approved low-resource settings and overload policy on representative constrained hardware. Verify detailed history, directories and approved views remain usable under the supported workload; exceed that workload deliberately and verify truthful completeness indicators and continued proxy operation. |
| AN-009 | Analytics records, observations, aggregates, directories, ingestion state and retained histories MUST remain node-local under NPX-028, with authorized access and no mandatory cross-node replication. Include applicable retained history in full node recovery archives as approved in DB-019, but exclude it from portable configuration exports. | Generate distinct traffic on multiple nodes, synchronize services and perform promotion/reconciliation; verify analytics isolation. Qualify both backup types, authorized access and restoration of applicable retained history without cloning identities or importing history as shared configuration. |
| AN-010 | The Analytics Center MUST remain within the approved integrated Go application, supported database engines and single-container architecture, subject to GOV-002. No mandatory separate analytics database service, external collector, full packet capture, body logging, SIEM, automatic threat detection/blocking, GeoIP/ASN enrichment or cross-node analytics aggregation is authorized by this decision. Any material additions require explicit approval. | Review source/data flow and actual runtime inventory; qualify required analytics against the approved engines and applicable platforms, including resource and failure behavior. Verify no unapproved analytics service, data collection or infrastructure dependency. |

#### Scope, restrictions and operational implications

- Option B and the owner's low-impact hardware qualification are binding. Essential-only analytics in A is not an authorized substitute for the full approved functionality. Performance is a design and release qualification obligation, not optional later tuning.
- The phrase “pi zero” does not identify a particular board or architecture. The original Raspberry Pi Zero/Zero W uses ARMv6, whereas the Zero 2 W uses an ARMv8-capable CPU; actual OS, Docker image, Go/runtime/dependency and native platform support must be verified. The previously approved architecture list includes ARMv7 and ARM64, not an explicit ARMv6 target. Do not silently interpret ARMv6 support as approved or exclude the owner's intended board without resolving the distinction. No particular board or numerical performance budget is approved yet.
- Proxy traffic and management responsiveness must be protected through measurable whole-application limits, not analytics-only estimates. Exact supported workload, CPU/RAM/disk and latency/throughput budgets, retention and storage defaults, database/ingestion implementation, cardinality handling, live refresh, export limits, metadata redaction and overload behavior remain OPEN.
- Detailed history is required but unlimited exact capture at arbitrary traffic volume on constrained hardware is not implied. Any reduction in collection fidelity must be explicit and accurately reported under the subsequently approved policy. The user has not approved a numerical retention period, sampling rate, memory target or minimum traffic capacity by this answer.
- Preserve NPX-028, DB-001–033, approved proxy/stream and access-control behavior, single-container deployment and GOV-002. No new service, automatic blocking or external telemetry is approved.
- No application code, live traffic configuration, database schema, production data, deployment or performance test has been changed. Actual low-resource hardware and native qualification evidence have not been established.

#### Required verification

Qualify real controlled HTTP/HTTPS and TCP/UDP workloads, per-service metrics, searchable detailed history, observed IP/UA directories, percentiles, denied requests, filtered exports and field sanitization. Exercise retention, large histories, high-cardinality input, concurrent queries, burst traffic and ingestion/storage failures. Measure total application/container memory, CPU, storage growth, throughput, latency and availability with analytics enabled versus a controlled baseline. Demonstrate sustained useful full Analytics Center operation on the subsequently approved low-resource native reference hardware, including normal background work and configuration changes, and bounded degradation under overload without misleading data-completeness claims. Record actual test hardware, architecture, OS, image, engine, traffic mix, resource limits, duration and observed results. No claims of Pi Zero-class compatibility or resource qualification may be made before applicable evidence exists.

### Q-048 — Low-resource operating profiles and analytics overload behavior

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Resource-efficient defaults with automatic resource protection: a single efficient implementation designed for constrained systems, configurable bounded retention, storage and processing limits, normal detailed collection within the qualified workload, proxy-first backpressure and controlled analytics detail loss or reduction under overload, truthful completeness reporting and automatic recovery. No mandatory hardware-profile selection.
- B — Selectable Low Resource, Standard and High Capacity profiles using the same bounded implementation, with documented resource/retention/collection differences and operator overrides. Retain automatic resource protection in every profile.
- C — Custom resource management requirements.

Advice presented: A makes lightweight operation the normal design rather than a special mode an operator must discover. The same efficient application should run on small devices and larger servers, with configurable limits. Both options require real constrained-hardware qualification and prioritize proxy traffic over perfect analytics completeness during overload. The illustrated priority ordering was explanatory, not a selected operating-system scheduler or approved UI design. No numerical resource or workload target was presented as approved.

#### Owner's verbatim answer

> Q-048 — My decision: Resource-efficient defaults with automatic resource protection

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| AN-011 | NPMi MUST use resource-efficient defaults and a single maintainable implementation designed for low-resource operation, including the full approved Analytics Center. Normal installation MUST NOT require selection of a Low Resource, Standard or High Capacity profile before the application can operate within its qualified constrained-hardware envelope. Larger installations MUST be able to adjust supported resource and retention limits without requiring a different implementation. | Deploy the same application release on approved constrained and larger reference systems, using ordinary defaults and supported limit adjustments. Verify all approved functionality, actual resource measurements and absence of a required special low-resource mode or separate analytics implementation. |
| AN-012 | NPMi MUST provide practical configurable detailed-history and aggregate retention, storage and analytics processing bounds. Defaults MUST be suitable for the subsequently approved low-resource workload; increasing limits MUST NOT remove all effective bounds. Validate changes and accurately communicate their effects on collection, retention and resource usage. Exact numerical defaults, adjustable ranges and accounting mechanisms remain OPEN. | Exercise default and customized limits, invalid values, large histories and sustained high-cardinality traffic. Verify enforced bounds, actual resource consumption, retention, useful detailed views and clear diagnostics. |
| AN-013 | Under ordinary supported traffic and within the configured resource envelope, NPMi MUST collect and expose the approved detailed analytics and aggregates without silently reducing functionality or sampling solely because the device is low-resource. Measurement semantics and retained coverage MUST be documented and accurately reported. | Run the approved representative constrained-hardware workload with detailed history, directories, per-host views, percentiles, filtering and exports enabled. Compare actual recorded and displayed data against independently observed traffic and verify operation within approved resource budgets. |
| AN-014 | NPMi MUST automatically prioritize proxy and stream operation during analytics resource pressure. Bound pending work and defer nonessential work where safe, including expensive refresh, query, aggregation and background activity. Analytics-induced blocking, uncontrolled memory growth and unbounded disk spill MUST NOT be used to preserve complete history. Necessary configuration and recovery operations MUST remain protected within the qualified operating envelope. | Generate normal, sustained and burst workloads while exercising concurrent analytics queries, exports, retention and configuration changes. Inject slow or unavailable analytics persistence and CPU/memory/storage pressure. Measure actual traffic availability, throughput, latency, administration responsiveness, pending work and total application resources against approved limits. |
| AN-015 | When bounded analytics capacity is exceeded, NPMi MUST allow controlled detail reduction or loss rather than materially compromise proxy operation. Preserve aggregate information where feasible; accurately distinguish measured loss, delayed processing and incomplete or unknown coverage. MUST NOT fabricate missing records, present partial aggregates as exact or silently alter collection semantics. Exact admission, degradation and completeness accounting mechanisms remain OPEN. | Exceed configured ingestion/processing/storage bounds with known real traffic. Compare observed request/session totals against retained records and displayed coverage; verify bounded work, truthful loss/uncertainty reporting and continued real proxy/stream operation. |
| AN-016 | NPMi MUST automatically return to normal approved collection and background processing when resource pressure subsides and necessary dependencies become available, without requiring manual mode switching or unbounded catch-up. Recovery MUST NOT conceal gaps created during overload or claim discarded records were recovered. | Induce repeated overload and recovery, unavailable analytics storage and application restart. Verify bounded recovery, normal subsequent detailed collection, accurate historical gaps and no sustained restart loop, backlog growth or ongoing service degradation. |
| AN-017 | Release qualification MUST include measured whole-application memory, CPU, persistent storage growth, proxy throughput, latency and availability, including actual native low-resource hardware operation with the approved detailed Analytics Center. Measure resource consumption of the complete application/container rather than only one Go process. Exact hardware, OS, architecture, workloads, test durations and numerical acceptance thresholds remain OPEN and must be explicitly resolved. | Run the same prebuilt release under the subsequently approved normal and overload workload matrix on native reference hardware. Record actual platform, configuration, engine, resource limits, measurements and failure behavior; demonstrate that approved numerical gates pass before claiming low-resource qualification. |
| AN-018 | Preserve AN-001–010, node-local analytics, independent runtime, approved persistence engines and the single-container architecture. Resource protection MUST NOT introduce mandatory resource profiles, separate analytics implementations, external collectors or permanent auxiliary services, or permanently disable approved features without explicit owner authorization. | Review architecture, deployment/runtime inventory and requirements traceability; verify automatic protection and normal detailed analytics without separate mandatory infrastructure or special operator-selected profiles. |

#### Scope, restrictions and operational implications

- Option A is approved. Mandatory named resource profiles from option B are not approved. Adjustable limits and an automatically protected efficient baseline are required; no particular settings layout or resource-control mechanism has been selected.
- Detailed collection is required under the approved normal workload. Controlled loss or detail reduction during overload is expressly permitted when necessary to protect service operation, with accurate reporting and automatic recovery. This is not authorization to remove the Analytics Center, silently sample normal traffic or promise complete records at arbitrary throughput.
- The exact Raspberry Pi Zero model, ARMv6 scope, native test hardware availability, supported workload, resource budgets, retention defaults, data completeness metrics, ingestion/storage design, overload thresholds and recovery mechanisms remain OPEN. Do not claim native Pi Zero compatibility or a numerical performance result without actual evidence.
- Preserve the approved architecture and deployment support decisions, including existing ARMv7/ARM64 obligations. No additional architecture is approved merely by accepting this resource policy.
- No application code, production configuration, analytics records, deployment, release or runtime benchmark has been changed.

#### Required verification

Qualify the full approved Analytics Center with ordinary resource-efficient defaults on the approved native low-resource reference hardware and a larger reference system. Measure whole-application resources, actual HTTP/HTTPS/TCP/UDP throughput and latency, administrative responsiveness, bounded history and storage, query/retention/export costs and data accuracy. Deliberately exceed resource budgets and inject failures; verify bounded pending work, traffic prioritization, truthful incomplete-coverage reporting and automatic recovery. Record actual numerical results against explicitly approved gates. Do not replace native hardware evidence with cross-compilation, emulation or idle startup.

### Q-049 — Low-resource reference hardware and ARMv6 scope

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Raspberry Pi Zero 2 W-class minimum reference target: qualify the complete prebuilt application on a native 512 MB Raspberry Pi Zero 2 W or explicitly approved equivalent constrained system, with a compatible supported Linux/Docker environment and previously approved architecture. Original ARMv6 Pi Zero/Zero W runtime support is not included. Establish separate measurable whole-application resource and workload budgets.
- B — Support both original Raspberry Pi Zero and Zero 2 W, including ARMv6: add ARMv6 to the supported deployment architectures and qualify both generations natively, retaining all approved functionality and resolving actual dependency/platform constraints.
- C — Custom minimum hardware requirements.

Advice presented: A provides a meaningful constrained-memory reference without extending the existing architecture scope to legacy ARMv6. The 512 MB installed RAM is total board memory, not a container allocation or an approved application memory budget. The proposed hardware is a qualification target, not evidence of achieved compatibility or performance.

#### Owner's verbatim answer

> Q-049 — My decision: Raspberry Pi Zero 2 W-class minimum reference target

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| AN-019 | NPMi MUST target native operation on a Raspberry Pi Zero 2 W-class system with 512 MB installed RAM, using an approved architecture and compatible supported Linux/Docker environment. Native qualification MUST use an actual Zero 2 W or an explicitly owner-approved equivalent constrained system; a faster or larger-memory board with a container memory limit MUST NOT by itself substitute for native reference-hardware evidence. | Identify exact board, processor, available physical memory, OS, kernel, Docker version, image architecture and storage. Execute the complete application on the approved native reference device and record actual measured results against the subsequently approved workloads and budgets. |
| AN-020 | The constrained-hardware qualification MUST exercise the complete approved application, including the Go administration service, NGINX, embedded SQLite, full Analytics Center, applicable native firewall functionality, configuration changes, persistence, certificate-related/background work and real HTTP/HTTPS/TCP/UDP traffic. Use resource-efficient defaults and automatic resource protection under AN-011–018. MUST NOT qualify a reduced-feature build or silently disable approved functionality to satisfy the target. | Run representative functional, sustained traffic, background processing, restart and resource-pressure tests on the native reference device. Inspect runtime inventory and actual effective configuration, analytics completeness, service continuity and resource measurements. Explicitly identify any inapplicable topology or unresolved platform capability rather than claim blanket support. |
| AN-021 | All previously approved deployment architectures and applicable platform obligations MUST remain in scope. Original ARMv6 Raspberry Pi Zero/Zero W support is not included in this decision. The same first-party Go application and approved single-container architecture MUST serve the constrained reference and other supported platforms; do not introduce a separate permanently reduced implementation. | Review actual build/dependency and platform qualification matrices, compare shipped features across supported architectures, and verify that ARMv6 is not falsely advertised or silently added. Verify the reference image on its native supported architecture. |
| AN-022 | The minimum reference target MUST have explicitly approved, measurable whole-application resource and workload acceptance budgets. Account for operating-system and Docker overhead, usable physical RAM, memory pressure and storage behavior; installed memory alone MUST NOT be treated as an application memory allowance. Measure complete-container resource use, actual traffic throughput/latency, analytics fidelity and stability under representative workloads. Exact numerical budgets remain OPEN in Q-050. | Record host and application memory accounting, CPU, storage growth, sustained traffic, response latency, administrative responsiveness and overload/recovery evidence under the subsequently approved benchmark conditions. Demonstrate compliance without unbounded growth or dependence on swap to conceal an unsustainable working set. |
| AN-023 | Release qualification MUST distinguish reference-hardware support from a universal performance guarantee for arbitrary workloads or deployment combinations. Actual compatible OS, Docker, NGINX, Go, SQLite, nftables and required dependency support MUST be verified before advertising compatibility. Unavailable hardware or material dependency/platform incompatibilities MUST be documented and explicitly resolved, not silently waived or substituted. | Establish actual native test availability, pinned compatible build/runtime dependencies and real installation/operation evidence. Record unsupported or unqualified combinations and require owner-approved resolution of material blockers before production qualification. |

#### Scope, restrictions and operational implications

- Option A is approved. ARMv6 expansion in option B is not approved. Preserve AN-001–018, all prior architecture requirements, GOV-002 and the single-container architecture.
- Raspberry Pi Zero 2 W-class is a constrained native qualification target, not a promise to sustain arbitrary traffic, cluster sizes, database histories or connection counts on a 512 MB device.
- An equivalent reference device requires explicit owner approval. Desktop tests, cross-compilation, emulation and memory-limited tests on larger hardware remain useful supplementary evidence, not a replacement for native reference qualification.
- The precise supported OS/runtime image, available physical test board, dependency versions, storage medium, benchmark traffic mix, duration and numerical resource/latency budgets remain OPEN. Actual native qualification hardware and evidence have not been established.
- No application code, deployment, production data, hardware procurement or runtime benchmark has been performed.

#### Required verification

Qualify the complete prebuilt application on the approved native 512 MB reference system with a documented compatible OS/runtime and normal resource-efficient defaults. Exercise all applicable approved functions, representative real traffic, detailed analytics, management, persistence, firewall behavior, background work and overload/recovery. Measure complete-container and host resource consumption, storage, throughput, latency, availability and data completeness against approved numerical budgets. Record actual test conditions, results and limitations. Preserve previously approved architecture qualifications and do not claim original ARMv6 board support.

### Q-050 — Low-resource performance acceptance budgets

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Lightweight quantified performance baseline. Whole-container idle working set at most 80 MiB and sustained normal-load working set at most 160 MiB, with total charged memory and reclaimable file cache also reported. Idle CPU at most 2% of one logical core averaged over five minutes after warm-up, excluding separately measured deliberate scheduled maintenance. Native SQLite reference workload: 10 configured HTTP proxy hosts, two TCP streams, one UDP stream, one administrator using analytics, 10 HTTP requests/second, up to 20 concurrent active TCP connections, representative bounded UDP traffic, 10 KiB HTTP responses and a 50% HTTP/50% HTTPS mix. Sustained 24-hour run, complete normal-load analytics, no crashes, OOM, application-induced traffic failures, sustained swap dependence or unbounded memory/storage growth. Analytics-added p95 latency at most 10 ms; throughput reduction at most 10% in a separate matched test against the same application with analytics collection disabled for test purposes. Ordinary administration read-request p95 at most 500 ms with representative retained history and active reference traffic, excluding explicitly identified long-running operations, which require separate resource and traffic-continuity qualification.
- B — Establish numerical budgets from actual native benchmark results: characterize an initial functional reference build, then obtain explicit owner approval of numerical budgets before broader implementation or final release qualification. No immediate numerical acceptance thresholds selected.
- C — Custom performance requirements.

Advice presented: A establishes objective engineering targets before implementation. The figures are targets, not demonstrated achievable results, maximum supported capacity, or hard limits on configuration. If actual native measurements reveal a material failure, optimize and report evidence; any revised requirement needs explicit owner approval. The memory percentages shown were illustrative comparisons to nominal installed board RAM, not measured host headroom.

#### Owner's verbatim answer

> Q-050 — My decision: Lightweight quantified performance baseline

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| AN-024 | On the approved native Zero 2 W-class reference system, the complete application container MUST achieve an idle working set of at most 80 MiB and a sustained ordinary-reference-load working set of at most 160 MiB using documented Linux cgroup memory accounting. Report total charged memory, reclaimable file cache separately, host usable RAM/headroom and pressure alongside the defined working-set metric. Include all NPMi processes, including NGINX, Go services, analytics and integrated background work. MUST NOT substitute Go heap or individual-process RSS for whole-container evidence. Exact sampling, warm-up and sustained-ceiling evaluation methodology remain OPEN. | Measure the complete container under documented idle and approved reference-load conditions on native hardware; record time series, working-set derivation, total charges, cache and host headroom. Verify both thresholds with the full approved feature set active where applicable. |
| AN-025 | Idle average application CPU usage MUST be at most 2% of one logical core over five minutes after warm-up, excluding deliberate scheduled maintenance that is separately measured. Report actual core-normalized CPU consumption rather than percentage of all processor cores without conversion. Normal background processing MUST NOT be arbitrarily excluded to manufacture an idle result. | Measure whole-container CPU time over a documented five-minute steady idle interval and separately characterize maintenance, backup, retention and other applicable background work. Verify the threshold and report test conditions. |
| AN-026 | Native normal-load qualification MUST use the embedded SQLite reference installation with 10 configured HTTP proxy hosts, two TCP streams, one UDP stream, one active analytics administrator, 10 HTTP requests per second, up to 20 concurrently active TCP connections, representative bounded UDP traffic, 10 KiB HTTP response payloads and an even HTTP/HTTPS traffic mix against a controlled reachable backend. Full detailed analytics and ordinary resource-efficient defaults MUST remain enabled. The exact UDP traffic rate, host routing distribution, TCP activity pattern, TLS connection reuse, retained history fixture, backend and client placement, and other reproducibility details remain OPEN and MUST be documented before testing. | Execute the approved fixture on native reference hardware using external traffic generation and controlled backends. Record actual offered/completed traffic by protocol, concurrency, configured services, enabled features, database state and workload parameters. Do not infer a maximum capacity from this minimum acceptance workload. |
| AN-027 | The complete application MUST sustain the approved normal reference workload for at least 24 hours with zero application crashes, OOM failures, application-induced traffic failures and lost normal-load analytics records. MUST exhibit bounded persistent growth and no unbounded memory trend or sustained swap dependence. Ordinary applicable background work and administration MUST be exercised; planned exclusions MUST be documented and separately qualified, not hidden. | Run the continuous native 24-hour test, reconcile actual request/session observations with retained analytics and documented retention semantics, inspect failure and resource-pressure evidence, and record memory/CPU/storage time series and traffic outcomes. Define objective growth-trend evaluation and normal-load retention fixture before qualification. |
| AN-028 | Analytics-added p95 proxy latency MUST be at most 10 ms, measured as the difference between matched enabled and disabled analytics collection tests on the same NPMi application, hardware, workload and routing configuration. In a separate matched throughput-capacity test, analytics MUST reduce achievable throughput by no more than 10% relative to the analytics-disabled test baseline. Control environmental variance and define success/error criteria and measurement methodology before testing. Analytics-disabled operation in this comparison is a test control, not authorization to remove the approved Analytics Center or require a reduced production build. | Execute repeated matched real traffic measurements under controlled conditions, record p95 latency and completed successful throughput for both states, report variation and compute the comparative penalty. Verify both limits using the approved benchmark contract and report absolute results alongside differences. |
| AN-029 | Ordinary administration read requests MUST have p95 response time of at most 500 ms with representative retained history and the active normal reference workload. Identify tested endpoints and request mix before qualification. Explicitly identified long-running operations such as backup, export and certificate issuance may be excluded from this read-request percentile but MUST be separately qualified for resource bounds, progress/failure reporting and proxy traffic continuity. | Execute representative management and analytics reads concurrently with normal traffic and populated history. Measure real end-to-end server request timing according to the approved measurement boundary, including pagination and filters. Separately run long operations and inspect resource and traffic impact. |
| AN-030 | Qualification MUST deliberately exceed the approved normal workload and configured analytics limits, verify automatic resource protection, bounded work and truthful reporting of delayed, reduced, dropped or unknown analytics coverage, and verify automatic recovery when pressure subsides. Normal-load zero-loss requirements MUST NOT be used to mandate unbounded queues or blocking proxy traffic during overload. Exact burst/overload workload and recovery-time acceptance criteria remain OPEN. | Run controlled overload and dependency-failure scenarios on native hardware, compare actual traffic and analytics coverage, and record resource bounds, service continuity and recovery time. Verify AN-014–016 without concealing lost records or claiming unlimited throughput. |
| AN-031 | The approved quantitative baseline MUST be a release acceptance gate, not merely an aspiration. A failed target requires documented diagnosis, optimization and requalification, or an explicit owner-approved revision before acceptance. Do not silently relax thresholds, substitute larger hardware, reduce approved functionality, change benchmark definitions to hide regressions or present unexecuted targets as measured results. Preserve prior platform, deployment, architecture and feature obligations. | Maintain reproducible benchmark definitions, artifacts, native hardware identification, raw measurements, pass/fail results and requirement traceability. Review any proposed change under GOV-001 and GOV-002 before treating it as binding. |

#### Scope, restrictions and operational implications

- Option A is approved; the numeric thresholds and reference workload above are binding. Option B's deferred initial numerical target selection is not approved.
- Working set and total charged memory are distinct. The 80/160 MiB thresholds apply to the defined working-set metric; total charged memory and actual host headroom must also be reported. No independent numerical total-charge limit or hard container memory cap has been approved by this answer.
- The benchmark workload is a minimum reference acceptance scenario, not a maximum number of hosts, connections or traffic supported by NPMi. Neither the 160 MiB threshold nor the reference workload authorizes a permanent feature-reduced build.
- Exact reproducible measurement methodology, UDP load, retained history size, storage limits and retention defaults, warm-up, sampling and trend evaluation, traffic generator/backend placement, TLS/connection pattern, recovery intervals, burst tests and higher-capacity scaling budgets remain OPEN. Resolve the fixture details before execution and obtain explicit approval for any material new or changed requirement.
- Actual native Zero 2 W-class test hardware availability, compatible OS/runtime/dependencies and measured feasibility remain unestablished. No benchmark has been performed. Preserve AN-001–023 and all previously approved architecture targets.
- No application code, production configuration, deployment, benchmark or hardware procurement has been performed.

#### Required verification

Qualify the full prebuilt application on the approved native hardware with the documented SQLite reference fixture and full Analytics Center. Measure whole-container idle and normal-load working set, total charged memory, cache, host headroom, idle CPU, 24-hour stability, actual traffic and complete normal-load analytics. Perform matched enabled/disabled latency and throughput tests, ordinary administration reads with populated history and separate long-running operations. Exercise overload, failures and automatic recovery; record actual data coverage and bounded storage/work. Publish reproducible evidence and pass/fail results against every approved threshold. Do not waive failed gates or claim qualification before evidence exists.

### Q-051 — Analytics retention and storage policy

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Conservative bounded defaults with configurable retention and storage limits. Detailed HTTP and applicable TCP/UDP history up to 7 days, hourly aggregates up to 30 days, daily aggregates up to 90 days, and a default per-node analytics storage budget of 256 MiB. Independently configurable finite retention and storage limits; expire oldest detailed records first, preserve aggregates where feasible, enforce the budget, accurately report effective coverage, protect unrelated data, and support authorized confirmed clearing.
- B — Extended retention with a larger default storage budget. Detailed history up to 30 days, hourly aggregates up to 90 days, daily aggregates up to 365 days, and a default 1 GiB analytics storage budget, with the same safeguards as A.
- C — Custom analytics retention requirements.

Advice presented: A is a conservative baseline for constrained hardware, with configurable increases for larger deployments. Time horizons are maxima subject to the storage budget, not guarantees of available history. Physical storage consumption and compatibility with the approved Q-050 benchmark remain unverified; the illustrated storage usage and proportions were synthetic, not measured results or final UI design.

#### Owner's verbatim answer

> Q-051 — My decision: Conservative bounded defaults with configurable retention and storage limits

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| AN-032 | NPMi MUST default to retaining individual HTTP request and applicable TCP/UDP connection/session history for up to 7 days, hourly aggregates for up to 30 days and daily aggregates for up to 90 days. Each retention horizon MUST be independently configurable within supported finite ranges. Retention durations are maximum age targets subject to available analytics storage and approved collection behavior, not guarantees that every historical record remains available until expiry. Exact supported ranges and expiry scheduling remain OPEN. | Use controlled timestamped real traffic and retained records, verify all three default horizons, change each independently and exercise time boundaries, restart and capacity-triggered expiry. Compare actual records and displayed coverage; verify invalid/unbounded settings are rejected. |
| AN-033 | Each node MUST default to a 256 MiB analytics storage budget, configurable within supported finite ranges. The budget MUST include analytics-attributable records, indexes, IP/user-agent directories and applicable persistent staging/journal overhead. The implementation MUST qualify real physical storage use, bound temporary growth and distinguish logical record expiry from physical space reclamation. MUST NOT describe a row-count estimate as a demonstrated physical byte limit or attribute an entire shared external database server's storage to one node. Exact engine-specific accounting and reclamation mechanisms remain OPEN. | Measure actual analytics-attributable storage on supported SQLite, MySQL and MariaDB installations, including indexes, journals, directories and staging. Exercise configured limits, high-cardinality inputs, retention, interrupted maintenance, restart and physical reclamation. Verify actual bounded consumption and report accounting limitations explicitly. |
| AN-034 | When the configured analytics storage budget is reached, NPMi MUST expire oldest detailed analytics first and remove associated obsolete directory entries as appropriate. Preserve useful hourly/daily aggregates where feasible within the budget; if aggregate expiry is necessary, shorten actual coverage and report the reason. MUST enforce the budget rather than permit indefinite growth in the name of preserving detail or aggregate history. Expiry MUST NOT resurrect records or invalidate surviving references and aggregate semantics. | Fill the configured budget with representative real traffic, trigger capacity expiry at different history ages and exercise high-cardinality directory data. Verify oldest-detail-first behavior, surviving aggregates and references, directory cleanup, bounded storage and accurate coverage/reason reporting. |
| AN-035 | Analytics retention, capacity expiry and storage reclamation MUST use bounded maintenance work and preserve the approved automatic resource protection policy. MUST NOT cause unbounded temporary files, memory/backlog growth or material proxy disruption within the approved operating envelope. Configuration, certificates, credentials, administrative/security audit records outside analytics scope, backups and unrelated database contents MUST NOT be deleted to satisfy analytics limits. | Exercise retention and reclamation during real reference traffic, concurrent queries and exports, inject storage and interruption failures, and inspect actual traffic, memory, storage, retained analytics and unaffected non-analytics records. Verify recovery and the approved performance requirements. |
| AN-036 | Authorized administrators MUST be able to view current analytics storage usage, configured limits, actual retained time coverage and applicable reasons for reduced coverage. Provide an explicitly authorized clear-analytics action requiring confirmation and bounded execution; it MUST clear only the selected analytics scope and preserve unrelated configuration, audit, credentials and other persistent data. Exact UI layout, selectable clearing scope and post-clear aggregation behavior remain OPEN. | Exercise actual time-based and storage-based expiry, collection gaps and administrative clearing. Compare UI/API status with database contents and measured storage; test unauthorized clearing, cancellation, interrupted clearing and subsequent collection. Verify unrelated records remain intact. |
| AN-037 | The approved storage and retention defaults MUST be qualified together with the binding Q-050 native performance and normal-load completeness requirements. Distinguish ordinary documented retention expiry from ingestion loss and reconcile accepted observations against actual retained data. MUST NOT silently increase the default budget, shorten an approved horizon, change measurement semantics or weaken zero normal-load analytics-loss qualification to make a benchmark pass. If the normal-load fixture and storage budget cannot be satisfied together under the approved retention contract, document evidence and obtain explicit owner approval of a resolution. | Run the approved native 24-hour reference workload with ordinary defaults, full analytics and reproducible history fixtures. Record offered/completed traffic, accepted and retained records, expiry, actual storage use, completeness, resource measurements and any capacity conflict. Qualify all prior numerical gates and explicitly resolve failures. |
| AN-038 | Analytics storage, retention and clearing MUST remain node-local under NPX-028 and integrated into the approved single-container application and supported database architecture. Retained persistent history MUST remain eligible for full disaster recovery as approved in DB-019; portable configuration backups MUST NOT include runtime history. No external analytics service, shared cluster history, unlimited retention or additional data collection is authorized. | Qualify distinct retention settings and histories on multiple nodes, synchronization/promotion, both backup types and restored analytics coverage. Inspect actual runtime inventory, local storage and non-analytics data preservation. |

#### Scope, restrictions and operational implications

- Option A is approved. The default 30/90/365-day and 1 GiB policy in option B is not approved as the ordinary baseline, although supported finite configuration ranges may permit administrators to choose longer retention and larger budgets.
- Default retention: detailed records up to 7 days, hourly aggregates up to 30 days, daily aggregates up to 90 days, with a 256 MiB per-node analytics storage budget. Capacity-triggered expiry can reduce effective coverage. The default is not a guarantee of 7 days of detailed history at every traffic rate.
- At the approved reference rate of 10 HTTP requests/second, a 24-hour run produces 864,000 HTTP requests before stream records. Actual per-record storage, indexes and storage amplification are unmeasured. Compatibility between this budget and the required native benchmark remains an explicit qualification risk; neither silent benchmark manipulation nor a relaxed prior gate is authorized.
- Exact configurable ranges, aggregation definitions, storage accounting, engine-specific journal/staging and physical reclamation, maintenance scheduling, clear scope, history fixture and data completeness reconciliation remain OPEN where material. Do not claim instantaneous physical shrink or verified capacity before real engine and hardware evidence.
- Preserve AN-001–031, NPX-028, DB-001–033 and the prior architecture, security and performance requirements. No new persistent analytics dependency or automatic threat-blocking behavior is approved.
- Actual native reference hardware availability and benchmark results remain unestablished. No application code, database, analytics history, production configuration, deployment or runtime test has been changed.

#### Required verification

Qualify all default and configurable retention horizons, actual 256 MiB default storage accounting, oldest-detail-first expiry, useful aggregate preservation, directory cleanup, bounded maintenance and authorized confirmed clearing using actual approved database engines. Test time/capacity boundaries, high-cardinality traffic, concurrent queries, interrupted maintenance, storage failures, restart, backup/restore and preservation of unrelated data. Measure actual physical storage and reclamation, distinguish expiry from ingestion loss, and demonstrate real traffic continuity and compatibility with the complete approved native 24-hour benchmark. Record actual resource, storage, completeness and recovery evidence. Resolve any conflict with previously approved gates explicitly.

### Q-052 — Practical HTTP traffic protection and analytics-assisted blocking

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Operator-configured protection and analytics-assisted manual blocking. Provide optional per-proxy-host HTTP request rate limits, concurrent connection limits, configurable burst allowance where applicable, explicit IP/CIDR and user-agent matching/blocking, and authorized temporary/persistent blocking actions initiated from observed analytics. Require review of scope and rule before application, support expiry and removal, use trusted client metadata, report actual enforcement and bound per-client state. No automatic abuse inference or automatic blocking.
- B — Manual protection with optional automatic abuse detection and blocking. All of A plus explicitly enabled detection of defined observable traffic patterns and automatic bounded temporary blocking, subject to additional approval and qualification.
- C — Custom HTTP protection requirements.

Advice presented: A provides practical lightweight application-layer protection without introducing continuous threat detection, false-positive risks and additional resource overhead. Distinguish HTTP protections from Access Lists and nftables network ingress policy. Example IP, synthetic counts, possible duration choices and interface were illustrative, not approved defaults or a final UI.

#### Owner's verbatim answer

> Q-052 — My decision: Operator-configured protection and analytics-assisted manual blocking

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| SEC-001 | NPMi MUST provide optional operator-configured HTTP request rate limits and concurrent connection limits for individual HTTP proxy hosts, with practical validated controls and configurable burst allowance where applicable. Limits MUST NOT be imposed on every host by default. Document actual rate units, keying, concurrency semantics, HTTP protocol applicability and rejection behavior; exact defaults and match mechanics remain OPEN. | Exercise real HTTP/HTTPS traffic below, at and above configured limits, burst traffic, concurrent connections/requests and supported HTTP versions. Verify actual enforcement, unaffected unconfigured hosts, validation and accurate response/event reporting. |
| SEC-002 | NPMi MUST provide explicit HTTP-layer IP address/CIDR and user-agent blocking controls. Support IPv4/IPv6 addressing and validated, bounded user-agent matching; identify exactly what request metadata is matched. MUST NOT treat a user-agent string as authenticated identity or imply that HTTP-layer blocks are network firewall rules. Exact user-agent match modes and response codes remain OPEN. | Send real requests from permitted and blocked IPv4/IPv6 sources, overlapping CIDRs and representative user-agent values, including missing, malformed and oversized headers. Verify configured matches, actual rejection, unaffected requests and bounded processing. |
| SEC-003 | Authorized administrators MUST be able to initiate a block from observed IP or user-agent history within the Analytics Center. Before activation, show the proposed rule and its effective service scope for explicit review. Support temporary and persistent blocks, expiration and deliberate removal through the management interface. An analytics observation alone MUST NOT create an enforcement rule. Exact duration options, scope selection and final interface remain OPEN. | Generate real traffic, select observed IP/UA records, review and apply temporary and persistent blocks, cancel a proposed action, remove and expire active blocks, and test unauthorized operations. Verify actual affected requests and unaffected services, not merely UI status. |
| SEC-004 | HTTP protection rules MUST support explicit individual-service scope and practical reuse across selected services, without introducing a general-purpose ordered rule editor or implicit host-wide network bans. Rule changes MUST follow the approved validated Save and Apply lifecycle, preserve last known-good configuration on failure and identify actual affected scope. Shared/local ownership and exact reuse semantics remain OPEN in Q-053. | Configure distinct and reused rules across multiple hosts; exercise creation, editing, removal, invalid rule activation and rollback. Verify actual per-host enforcement, unchanged unrelated services and truthful effective status. |
| SEC-005 | Source-keyed protection and analytics-assisted IP blocking MUST respect the approved trusted client-address and forwarding-header policy. Untrusted client-supplied headers MUST NOT bypass limits or cause another source to be blocked by impersonation. HTTP protection MUST preserve existing Access List explicit-deny requirements, approved network firewall restrictions and independent management/recovery access. Exact protection composition and status precedence remain OPEN. | Exercise direct clients, authorized upstream proxies and spoofed forwarding headers; test overlapping Access Lists and protection rules, actual IPv4/IPv6 requests, management access and network firewall behavior. Verify an HTTP protection rule does not override an existing denial or expand allowed traffic. |
| SEC-006 | NPMi MUST accurately expose actual HTTP protection denials and limit events within applicable approved analytics/security views. Distinguish configured rules, actual enforcement and incomplete telemetry; MUST NOT classify observed IP/UA data as proof of malicious intent or present dropped analytics events as complete counts. Preserve AN-001–038 sanitization, retention and resource protection. | Compare controlled traffic and actual enforcement outcomes with recorded events, filters and exports. Inject analytics failure and overload; verify enforcement remains independent of analytics processing and coverage limitations are reported without fabricated counts or sensitive data retention. |
| SEC-007 | Protection processing and per-client state MUST remain explicitly bounded and resource-efficient, including under high-cardinality inputs, concurrent requests and bursts. Qualification MUST preserve the approved native low-resource performance and independent proxy-runtime requirements; analytics-assisted blocking MUST NOT require an unbounded in-memory client directory or continuous background threat-analysis engine. | Exercise configured protection under representative native reference traffic and high-cardinality/burst conditions; measure whole-container memory, CPU, throughput, latency, state bounds and recovery. Verify actual enforcement and no unbounded growth, while preserving AN-019–038 acceptance gates. |
| SEC-008 | NPMi MUST NOT automatically infer abuse or impose automatic blocks from analytics under this decision. Explicit operator-configured rate/connection limiting and expiry of operator-created temporary blocks are approved; autonomous detection-based bans are not. No comprehensive WAF, SIEM, CAPTCHA service, reputation feed, automatic nftables bans, external security service or additional mandatory container is authorized. | Review runtime, dependencies, configuration and enforcement paths; send unusual and high-volume traffic without an applicable configured rule and verify no unsolicited ban is created. Verify deliberate configured protections and expiry operate as approved. |

#### Scope, restrictions and operational implications

- Option A is approved. The automatic abuse detection and blocking expansion in option B is not approved.
- HTTP request and connection limits are explicit configured protections, not inferred automatic security policy. Expiring a manually configured temporary block does not constitute automatic abuse detection.
- Analytics is a source for authorized operator actions, not an enforcement dependency or proof of client identity. HTTP-layer protection is distinct from Access Lists and native nftables ingress rules. An HTTP allow or lack of a protection match does not bypass an existing applicable denial.
- Exact protection policy ownership across NPMX, permitted reuse scope, rule precedence, rate/connection keys, HTTP version semantics, match modes, rejection status, temporary duration/expiry coordination, state bounds, authorization and final UI remain OPEN where material. Q-053 resolves shared versus local configuration and enforcement ownership.
- Preserve the approved primary-coordinated editing, local infrastructure and administration, independent runtime, detailed node-local analytics and low-resource performance requirements. No synchronization of raw analytics or live per-client counters is authorized.
- Actual native reference hardware availability, performance and analytics storage qualification remain unresolved. No application code, proxy configuration, firewall rule, production traffic, deployment or runtime test has been changed.

#### Required verification

Qualify real HTTP/HTTPS rate and connection limits, burst behavior, IP/CIDR and user-agent rules, trusted source handling, analytics-assisted temporary/persistent block creation, review, cancellation, expiry and removal. Exercise authorized and unauthorized operations, service reuse and scope, interactions with existing Access Lists and network firewall, failed activation and actual observed enforcement. Inject analytics failures and high-cardinality workloads, measure whole-container resource use and verify enforcement remains independent of telemetry. Demonstrate compatibility with all approved native performance gates and no automatic detection-based bans or additional security services.

### Q-053 — NPMX HTTP protection policy ownership

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Shared service protection rules with independent local enforcement. Synchronize HTTP rate/connection limit settings and explicit IP/CIDR and user-agent rules, including operator-created temporary and persistent blocks, as selected shared service configuration. Use primary-coordinated commits from any connected node, independent validation and bounded local enforcement counters. Temporary rules carry a common absolute expiration and cease enforcement locally even during disconnection. Do not replicate raw analytics or live counters, resurrect expired rules or allow independent disconnected shared edits without approved promotion. No additional node-local HTTP block override layer.
- B — Shared baseline protection with optional node-local HTTP blocks. All of A plus explicitly node-local temporary/persistent HTTP blocks that may add restrictions on one node, including during a primary outage; local rules cannot weaken applicable shared restrictions.
- C — Custom protection synchronization requirements.

Advice presented: A is the practical consistent service-policy model under GOV-002 and Q-040. A configured limit is enforced independently on each serving node, not as a combined cluster-wide quota. B offers additional local-only blocking during a primary outage but adds a separate ownership and lifecycle boundary. Unreachable peers may not receive newly committed rules or early removals until reconnection. The example client IP, rate value and diagram were illustrative, not approved defaults or final designs.

#### Owner's verbatim answer

> Q-053 — My decision: Shared service protection rules with independent local enforcement

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| SEC-009 | HTTP rate/connection limit settings and explicit HTTP IP/CIDR and user-agent rules, including manually created temporary and persistent blocks, MUST belong to the selected shared proxy service configuration in NPMX. Authorized edits from any connected node MUST follow the approved active-primary commit and replication workflow, including validated Save and Apply, coherent references and durable revision tracking. | Create, modify and remove representative rules from primary and secondary nodes; inspect committed revisions, actual per-node activation, real affected HTTP/HTTPS traffic and unaffected services. Exercise invalid rules and interrupted synchronization. |
| SEC-010 | Before applying a protection rule, including one initiated from local analytics, NPMi MUST identify the selected affected proxy services and the shared cluster scope. MUST distinguish authoritative committed policy from each node's actual active enforcement and report pending, failed or unknown activation accurately. A disconnected peer MUST NOT be represented as enforcing a new rule or early removal without evidence. | Create and remove rules with connected, disconnected and failed-activation peers; compare displayed status with actual committed/active revisions and real requests. Exercise review, cancellation and unauthorized operations. |
| SEC-011 | Each applicable node MUST independently validate and enforce its locally active shared HTTP protection policy using approved trusted client metadata and bounded local rate/connection counters. Limits MUST be applied independently per serving node according to documented keying and scope, not advertised as a combined cluster-wide quota. Raw analytics, live counters and node-local traffic observations MUST NOT replicate as shared configuration. | Generate simultaneous traffic with distinct client patterns on multiple nodes; verify independently enforced configured limits, actual denial outcomes, local analytics isolation, bounded state and no distributed counter dependency. |
| SEC-012 | Operator-created temporary shared HTTP blocks MUST carry a common absolute expiration and cease enforcement on each applicable node at expiry, including when disconnected from the primary. Expiry MUST NOT rely exclusively on receipt of a replicated deletion. Expired rules MUST NOT be resurrected by restart, stale snapshots, reconnect, promotion or restoration. Document clock requirements, uncertainty and failure behavior; exact enforcement and clock-skew handling remain OPEN. | Create temporary rules, disconnect peers across expiration, restart nodes, replay stale revisions and restore representative older backups. Exercise clock offset and clock failure under the subsequently approved design; verify actual requests, expiration state and diagnostics without an indefinite unintended ban or false claim of synchronized enforcement. |
| SEC-013 | Creating, modifying or removing shared HTTP protection rules MUST remain subject to primary-coordinated authority. Ordinary disconnected secondaries MUST NOT independently commit shared rules or removals without explicitly approved promotion. Temporary expiry under SEC-012 is local enforcement of an already committed policy, not an independent shared edit. No additional node-local HTTP block override layer is authorized. | Isolate a secondary, attempt shared rule changes and verify rejection/actionable status and continuing existing service traffic. Exercise expiry while disconnected, authorized temporary/permanent promotion and reconciliation, and verify shared-policy authority and effective rules. |
| SEC-014 | Protection policy synchronization, local enforcement and expiry MUST preserve existing Access List denials, node-local management trusted networks, firewall mode/manual host-service rules, authorized recovery paths and independent local administration. Shared HTTP rules MUST NOT silently become nftables network bans or weaken any applicable network/access restrictions. | Use nodes with different network/firewall settings and local administrative accounts, synchronize protection changes, exercise overlapping denials and both promotion types, and verify actual HTTP/network traffic, independent management and unaffected host services. |
| SEC-015 | Shared protection state, removal and expiry MUST survive synchronization interruption, restart, stale reconnect, promotion, reconciliation and approved backup/restore without silent resurrection or loss of accepted changes. Preserve the approved distinction between portable service configuration and full node recovery. Genuine conflicting revisions MUST follow the approved reconciliation policy; do not resolve conflicts through silent last-write-wins. | Exercise additions, edits, removals and expiry across revision divergence, both promotion types, stale reconnect and both backup types. Verify committed policy, actual enforcement, local identities and approved conflict handling. |
| SEC-016 | Protection synchronization and enforcement MUST remain within the approved single-container, resource-efficient architecture and native performance acceptance gates. No distributed rate-limit counter service, global quota engine, automatic threat detection, raw analytics replication, separate HTTP-block override system or mandatory additional service is authorized. | Inspect architecture, runtime and dependency inventory; exercise shared protections under the approved native reference workload and high-cardinality/burst/failure scenarios. Measure resource bounds, real traffic continuity and enforcement independently of analytics availability. |

#### Scope, restrictions and operational implications

- Option A is approved. The additional node-local HTTP block layer in option B is not approved. Preserve SEC-001–008, NPX-001–051 and all prior proxy, firewall, analytics and performance requirements.
- Shared rule configuration is not shared enforcement state. Each node independently enforces its locally active revision; ordinary asynchronous propagation cannot guarantee instant identical enforcement on disconnected peers. A per-node limit is not a cluster-wide combined quota.
- Temporary expiry is an approved locally evaluated property of a shared rule. Explicit early removal is a shared edit and may remain unapplied on disconnected peers until synchronization. Do not confuse these operations.
- Exact rate/connection keys and HTTP semantics, user-agent match modes, denial response codes, practical reuse scope, rule composition, time/clock requirements and failure handling, bounded state, authorization and implementation mechanism remain OPEN where material. No specific dependency, algorithm, default rate or block duration is selected.
- Preserve the distinction between node-local network firewall rules and shared HTTP protections. No automatic detection or banning is approved.
- Native low-resource hardware availability, the approved numerical performance gates and physical analytics storage qualification remain outstanding. No application code, production rule, cluster state, deployment or runtime test has been changed.

#### Required verification

Qualify real HTTP/HTTPS traffic on multiple nodes with shared rate/connection settings and explicit IP/CIDR and user-agent rules. Exercise edits and analytics-assisted blocking from any connected node, selected-service scope, actual local counters, failed activation, disconnection, early removal, absolute expiry across disconnection and restart, stale reconnect, promotion, reconciliation and approved backup/restore. Verify actual denial outcomes, preserved Access Lists and independent local management/firewall rules, truthful per-node status and no raw analytics/counter replication. Measure resource bounds and qualify the approved native performance contract without an additional coordination service.

### Q-054 — Administration accounts and permissions

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Multiple local accounts with Administrator, Operator and Viewer roles. Provide practical built-in role boundaries, delegated ordinary service administration and read-only inspection without granting unrestricted secret access or sensitive system administration. Keep accounts, permissions and sessions node-local, enforce authorization on the server, and preserve trustworthy authorization of secondary-originated shared edits.
- B — Built-in roles with customizable granular permissions. Include A and additionally support custom roles or explicit capability assignments, requiring additional permission-model qualification.
- C — Multiple administrator-only accounts. Support distinct local identities with equivalent full administrative authority but no delegated operator or viewer roles.
- D — Custom user and permission requirements.

Advice presented: A provides practical delegation without requiring an enterprise identity platform or custom role editor. UI visibility is not an authorization boundary. Node-local accounts must not imply shared login credentials or sessions. The illustrated permission matrix represented proposed functional boundaries, not a complete action-level specification or final UI design.

#### Owner's verbatim answer

> Q-054 — My decision: Multiple local accounts with Administrator, Operator and Viewer roles

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| ADM-001 | NPMi MUST support multiple individually identifiable local administrative-interface accounts with three built-in roles: Administrator, Operator and Viewer. Provide an authorized account lifecycle including creation, modification, disabling/removal and role assignment, with individual action attribution. Accounts, roles, credentials, sessions and local recovery access MUST remain node-local under NPX-027. | Create distinct accounts in all three roles, exercise their lifecycle and authentication, verify individual attribution and inspect separate account stores on paired nodes through synchronization and promotion. |
| ADM-002 | Administrator MUST have authority to administer the complete application, subject to the approved authorization, explicit confirmation, recovery and subsequently approved elevation requirements. User management, authentication/security configuration, infrastructure/network firewall administration, NPMX membership and authority transitions, database settings, backup/restore, updates and sensitive system operations MUST be restricted to appropriately authorized Administrators. Administrator status MUST NOT bypass existing data-protection or recovery safeguards. | Exercise authorized administrative operations and direct UI/API attempts by Operators and Viewers, including user/role modification, firewall changes, cluster promotion, backup/restore and updates. Verify actual enforcement and retained explicit confirmation/recovery safeguards. |
| ADM-003 | Operator MUST support ordinary authorized service administration, including proxy hosts, redirection hosts, 404 hosts, streams, upstream pools, Access Lists, certificate management and approved HTTP protection controls, alongside permitted service health and analytics inspection. Operator MUST NOT gain system administration, user/role management, cluster membership/promotion, database administration, update or backup/restore authority merely by managing services. All changes remain subject to existing validated Save and Apply and primary-coordinated shared editing requirements. | Exercise representative create/edit/delete and inspection workflows across approved service types using an Operator account, including actual activation and secondary-originated shared edits. Verify sensitive administrative actions are denied server-side. Exact action-level certificate and secret-management boundaries require further design. |
| ADM-004 | Viewer MUST provide read-only access to permitted service configuration, analytics and system health. Viewer MUST NOT create, modify, delete, activate or otherwise change protected application state or perform privileged administrative operations. Read-only access MUST NOT imply unrestricted access to secrets, private key material or sensitive recovery information. | Authenticate a Viewer and exercise permitted service, analytics and health views; attempt mutations through UI, API and direct requests, including indirect state-changing actions. Verify no unauthorized changes or sensitive disclosure. |
| ADM-005 | NPMi MUST distinguish authorization to use or select an existing credential-backed resource from authorization to disclose, replace or administer its stored secret. Ordinary Operator and Viewer readback MUST NOT expose private keys, provider credentials, administrative credentials, peer authentication material or unrelated recovery secrets. Sensitive readback and credential lifecycle permissions MUST be explicitly defined and qualified, rather than inferred from broad feature access. | Inspect UI/API responses, exports, logs and errors for each role using populated certificate, DNS-provider, Access List and cluster credentials. Exercise authorized resource use, unauthorized retrieval/replacement attempts and appropriate administrative credential operations. |
| ADM-006 | Authorization MUST be enforced consistently at server-side endpoints and protected operation boundaries, with UI controls reflecting effective permissions. Hiding navigation or disabling a button MUST NOT be the sole enforcement mechanism. Role changes, account disabling/removal and privilege revocation MUST take effect according to an explicitly defined session/revocation contract. Prevent self-assignment of unauthorized privileges and accidental removal of the last usable authorized recovery/administration path. | Exercise direct API requests, stale sessions, role changes, forged identifiers, unauthorized escalation and account removal/disablement. Verify actual server decisions, effective permissions, revocation and safe handling of last-administrator/recovery scenarios. Exact revocation timing and recovery mechanism remain OPEN. |
| ADM-007 | NPMX MUST preserve node-local accounts, permissions and sessions while allowing appropriately authorized shared operations originating on any connected node under NPX-033 and the approved primary-coordinated model. Shared requests MUST have trustworthy authorization and attribution without copying local credentials or reusing a remote node's login session. Local role names alone MUST NOT be accepted as an unauthenticated authority assertion. | Use paired nodes with different local accounts and roles; exercise authorized and denied shared edits, forged/replayed authority assertions, account revocation, peer revocation and both promotion types. Verify actual primary acceptance decisions, individual attribution, local account isolation and retained independent administration. Exact cross-node authorization mechanism remains OPEN. |
| ADM-008 | The administrative role model MUST remain practical and resource-efficient within the approved single-container architecture. No custom role builder, per-object ACL system, organizational tenancy, shared administrative account database, external identity provider, mandatory directory integration or additional service is authorized by this decision. Secure authentication, session management, two-factor policy, elevation and recovery remain separate required decisions, not optional omissions. | Review the actual authorization model, role/endpoint matrix, runtime and dependencies; qualify all approved role workflows on supported deployments and native constrained hardware. Verify no unapproved role or external identity infrastructure is required. |

#### Scope, restrictions and operational implications

- Option A is approved. Custom granular roles in B and administrator-only delegation in C are not approved. Preserve NPX-027/033, GOV-001/002, and the approved management network, firewall, proxy, certificate, analytics, backup and promotion contracts.
- Operator certificate management and Access List management do not automatically authorize unrestricted secret disclosure or replacement. The exact action-level permission matrix, sensitive metadata visibility, certificate issuance and credential administration boundaries must be explicitly resolved where material before implementation.
- Accounts and roles remain local to each node. Shared service editing requires a trustworthy, qualified cross-node authorization contract rather than synchronized logins. No particular authentication protocol, assertion format, identity provider or dependency is selected.
- Password policy, secure first-run enrollment, credential storage, two-factor authentication, sessions, privileged-action elevation, account recovery, audit retention and exact revocation timing remain OPEN. Q-055 addresses local authentication and two-factor policy.
- The approved native performance and storage qualification remains outstanding. No application code, production accounts, credentials, roles, configuration, deployment or runtime test has been changed.

#### Required verification

Qualify all three built-in roles with real local accounts, server-side endpoint and operation authorization, account lifecycle, revocation, direct API bypass attempts, protected secret handling and individual attribution. Exercise actual service configuration and activation as an Operator, read-only inspection as a Viewer and authorized sensitive administration as an Administrator. Test paired nodes with independent local identities and trustworthy shared-operation authorization, including revoked accounts/peers, replay, promotion and reconciliation. Preserve recovery paths and qualify the full action-level permission matrix and subsequent authentication requirements before release. Record actual authorization and runtime evidence.

### Q-055 — Local authentication and two-factor authentication

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A with binding clarification that two-factor authentication is never enabled by default for any user.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Local authentication with optional TOTP and administrator-enforceable two-factor policy. Local username/password authentication, authenticator-app TOTP enrollment for all three roles, protected enrollment secrets, independently retained single-use recovery codes, voluntary enrollment and explicit administrator enforcement for selected roles or all accounts. Do not force two-factor enrollment during ordinary initial setup.
- B — Local authentication with mandatory Administrator TOTP by default. Include A but require privileged-account enrollment before ordinary administrative access by default.
- C — Local username/password authentication only, without integrated two-factor authentication.
- D — Custom authentication requirements.

Common requirements presented for all options: secure initial account creation without a shipped universal password, qualified modern password hashing, bounded login-abuse protection, protected transport under the approved Admin HTTPS policy, secure sessions, server-side authorization and recoverable account lifecycle.

Advice presented: A provides a practical local second-factor capability without requiring external authentication, email or SMS services. Administrator enforcement remains a deliberate policy choice. The illustrative login, enrollment/recovery interface and six-digit display were not approval of final page design, TOTP parameters, session or recovery implementation.

#### Owner's verbatim answer

> Q-055 — My decision: Local authentication with optional TOTP and administrator-enforceable two-factor policy
> Additional binding requirements: two factor should never be enabled by default for any user.

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| ADM-009 | NPMi MUST provide secure local username/password authentication for Administrator, Operator and Viewer accounts, with deliberate authorized first-run account creation and no shipped universal default password. Store passwords using a qualified modern salted password hashing mechanism with parameters appropriate to the approved security and constrained-hardware requirements. MUST NOT store plaintext or reversibly encrypted login passwords or disclose passwords/hashes in ordinary readback, logs or diagnostics. Exact password policy, algorithm, parameters and bootstrap mechanics remain OPEN. | Qualify first-run setup, account creation, password verification/change, invalid credentials, restart, stored credential protection and secret redaction using real accounts. Measure actual hashing resource costs on the native reference device and verify that initial setup cannot be claimed by an unauthorized source. |
| ADM-010 | Two-factor authentication MUST be disabled by default for every user and every built-in role, including the initial Administrator and subsequently created Administrators, Operators and Viewers. The default node-wide and role-based enforcement policy MUST be off. Installation, ordinary account creation, role assignment, restart or update MUST NOT automatically enroll a user, activate a second factor or impose an unrequested enforcement policy. Preserve previously explicitly enrolled factors and explicitly configured enforcement across restart, update and approved recovery/migration; do not interpret this default as authorization to disable an existing deliberate security configuration. | Perform fresh installation, first-run Administrator creation and account creation in every role using defaults; verify ordinary password login without a second-factor challenge or enrollment requirement. Exercise restart, role changes and updates and verify no default activation. Separately qualify preservation of explicitly enrolled factors and deliberately configured enforcement, including approved migration. |
| ADM-011 | NPMi MUST provide optional native authenticator-app TOTP enrollment for all three roles. Enrollment MUST be an explicit authorized operation, verify possession of the proposed authenticator before activating it, protect the enrollment secret, and support authorized factor replacement or disabling subject to applicable enforcement policy. MUST NOT mark an unconfirmed factor active or bypass an already enrolled factor through ordinary login. Exact TOTP parameters, enrollment, replacement and secret-protection mechanism remain OPEN. | Qualify interoperability with actual authenticator applications, deliberate enrollment, cancellation, invalid confirmation, replacement and disabling; inspect stored secret protection and ordinary UI/API/log output. Verify enrolled accounts require the approved second factor and unenrolled accounts under the default policy do not. |
| ADM-012 | Authorized Administrators MUST be able to explicitly enable local two-factor enforcement for all accounts or selected built-in roles. Policy activation MUST clearly disclose affected accounts, use a guided secure enrollment path where necessary, and preserve an authorized recoverable administration path. An account subject to deliberately enabled enforcement MUST NOT bypass the requirement merely because it has not yet enrolled. A policy requirement is distinct from automatic factor enrollment: no account may be marked enrolled without explicit verified enrollment. Exact policy transition and unenrolled-account access boundary remain OPEN. | Enable and disable enforcement deliberately for Administrators, selected roles and all accounts; exercise already enrolled and unenrolled accounts, role changes, unauthorized policy requests and last-administrator recovery. Verify effective policy, restricted enrollment where required, actual login enforcement and no automatic enrollment or silent bypass. |
| ADM-013 | NPMi MUST support independently retained single-use recovery codes for explicitly enrolled TOTP accounts. Generate and deliver codes through a protected authorized workflow, protect stored verification material, prevent reuse including concurrent redemption, and support deliberate authorized regeneration/revocation. Recovery codes MUST NOT become a default login requirement for users who have not enrolled TOTP or a standing second-factor bypass. Exact code format, entropy, lifecycle and recovery session scope remain OPEN. | Generate and retain recovery codes through enrollment, use a valid code once in the approved recovery flow, attempt reuse and concurrent redemption, regenerate codes and test revoked/incorrect material. Inspect persistence, secret redaction, authorization and actual second-factor enforcement. |
| ADM-014 | Authentication MUST enforce enrolled or explicitly required second factors at applicable login boundaries and resist replay, brute force and unauthorized enrollment/recovery. Login-abuse protection MUST be bounded and resource-efficient for the approved native hardware; MUST NOT allow uncontrolled hashing work, unbounded client tracking or a trivial permanent account lockout. Respect approved trusted client metadata and management network restrictions. Exact throttling, replay handling, clock tolerance and failure behavior remain OPEN. | Exercise valid, invalid, expired and replayed TOTP codes, concurrent verification, repeated password and factor failures, spoofed client metadata, clock uncertainty and high-cardinality abuse. Verify actual authentication decisions, bounded CPU/memory, useful diagnostics and continued authorized administration/proxy operation. |
| ADM-015 | Local authentication, TOTP enrollment secrets, enforcement policy, recovery codes and sessions MUST remain node-local under NPX-027 and ADM-001–007. Shared NPMX service edits MUST use the approved trustworthy authorization contract without synchronizing login credentials, second-factor secrets or local sessions. Full node recovery MAY recover the same authorized node's protected persistent authentication state under DB-019/024; portable configuration backups MUST NOT carry local administrative authentication material. | Configure different login and TOTP policies on paired nodes, synchronize shared edits and exercise both promotion types, revocation and approved backup/restore. Verify independent authentication enforcement, authorization, identities and protected recovery boundaries. |
| ADM-016 | Authentication MUST preserve approved Admin transport protection, server-side role enforcement, secure session and recovery requirements and the single-container resource-efficient architecture. No mandatory external identity provider, SMS/email delivery service, passkey/WebAuthn, SSO/LDAP/OAuth integration or additional permanent service is authorized by this decision. Optional TOTP MUST NOT become mandatory by default through another feature's implementation. | Review actual dependencies, configuration defaults, authentication/authorization boundaries and recovery behavior; qualify login with and without deliberate TOTP enrollment on supported deployments and the native reference target. Verify absence of unapproved authentication dependencies. |

#### Scope, restrictions and operational implications

- Option A and the owner's additional binding requirement are approved. Default mandatory Administrator TOTP from option B is expressly excluded. The password-only product scope in C is not approved because optional TOTP capability remains required.
- Default two-factor state is disabled for all users and roles; default policy enforcement is off. Administrators may subsequently opt into enforcement explicitly, and users subject to an enabled policy must complete the approved secure enrollment flow. Policy enforcement never implies that NPMi can enroll a user's authenticator without verified participation.
- Existing explicitly configured security state must be preserved. Do not disable previously enrolled factors or deliberate enforcement on upgrade, restart or recovery merely to reproduce fresh-install defaults.
- Exact password policy and hashing parameters, initial setup trust/bootstrap, TOTP and recovery code formats, enrollment and policy-transition flow, protected secret storage, login-abuse thresholds, session management, privileged-action elevation, account recovery and revocation details remain OPEN where material. No particular library, default timeout, factor format or authentication protocol beyond the approved username/password and TOTP capability is selected.
- Preserve ADM-001–008, approved node-local administration, management trusted networks, HTTPS policy, backup/recovery, NPMX authorization and native performance gates.
- No application code, production accounts, factor enrollments, authentication policy, credentials, deployment or runtime tests have been changed. Actual native performance qualification and dependency selection remain outstanding.

#### Required verification

Qualify secure initial local account setup, password creation/change and protected hashing, authentication abuse handling and all three roles. Explicitly verify that fresh installation and ordinary account creation in every role do not enable or require two-factor authentication by default. Exercise deliberate TOTP enrollment, confirmed activation, authenticator interoperability, optional and explicitly enforced role/all-account policies, valid/invalid/expired/replayed factors, single-use recovery codes, replacement and revocation, restart and recovery, unauthorized bypass attempts and node-local isolation. Verify existing explicitly configured security state persists through approved updates and recovery, the last authorized administration path remains recoverable and actual resource usage complies with the approved native hardware budget. Record actual authentication, authorization, security and runtime evidence.

### Q-056 — Administrative sessions and sensitive-action elevation

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Persistent sessions with targeted, time-limited administrative elevation. Ordinary sessions persist across navigation and browser restarts within configurable idle and absolute expiry limits. Require recent authentication only for defined sensitive operations, with a short configurable elevation window bound to the authenticated session and authorized operation scope. Preserve explicit destructive-action and authority-change confirmations. Reauthenticate with the account's password and its enrolled or explicitly required second factor where applicable.
- B — Persistent sessions with reauthentication for every sensitive operation. Preserve bounded sessions and targeted sensitive-operation scope, but require separate fresh authentication for every applicable operation.
- C — Persistent sessions without separate administrative elevation. Rely on a valid session, role authorization and explicit confirmations without a separate recent-authentication safeguard.
- D — Custom session and elevation requirements.

Common requirements presented: protected server-validated sessions, secure cookie and transport handling where applicable, CSRF protection for state-changing browser requests, bounded lifetime, logout and revocation, session rotation at authentication and privilege boundaries, server-side authorization and deliberate destructive-operation/authority-change confirmation.

Advice presented: A balances protection of genuinely sensitive operations against repetitive prompts during ordinary administration. Elevation is not a permanent privilege grant, a substitute for role authorization or a reason to require TOTP by default. The example 15-minute duration and illustrative interface were not approved defaults or final UI designs.

#### Owner's verbatim answer

> Q-056 — My decision: Persistent sessions with targeted, time-limited administrative elevation

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| ADM-017 | NPMi MUST support persistent authenticated local sessions across ordinary navigation and browser restarts within a configurable bounded session policy, including idle and absolute expiration. Sessions MUST be independently revocable through explicit logout and authorized administrative session revocation. Persistence MUST NOT imply indefinite login or bypass of expired or revoked sessions. Exact durations, default browser persistence behavior and session storage mechanism remain OPEN. | Authenticate each role, exercise navigation, browser closure/restart, idle and absolute expiry, logout and authorized revocation; verify actual server acceptance/rejection and protected state across applicable application restarts. |
| ADM-018 | Session handling MUST use protected server-validated authentication state, secure cookie attributes and transport handling where applicable, CSRF protection for state-changing browser requests, and session rotation at authentication and applicable privilege boundaries. Preserve the approved HTTPS-default Admin and trusted-source restrictions, including any explicitly authorized HTTP-mode limitations; MUST NOT silently downgrade transport security. Exact token format and rotation/revocation implementation remain OPEN. | Exercise session fixation, stolen/expired token replay, CSRF, direct endpoint calls, transport/cookie behavior and authentication transitions using actual browser and API requests. Verify protected session state, no secret leakage and accurate invalidation. |
| ADM-019 | Routine authorized service management MUST NOT require repeated administrative reauthentication. Ordinary proxy, redirect, stream, upstream, Access List, certificate and HTTP protection management and analytics inspection MUST remain accessible under valid role-authorized sessions, subject to separately applicable sensitive-secret operations, explicit confirmations and validation. Elevation MUST NOT become a general prerequisite for ordinary navigation or Save and Apply. | Perform representative ordinary workflows repeatedly as appropriate roles with a valid session and no active elevation. Verify successful authorized operations without unnecessary password/TOTP prompts, while unauthorized actions remain denied and required confirmations remain enforced. |
| ADM-020 | NPMi MUST require recent reauthentication for a defined limited set of sensitive administrative operations, including authentication/privilege/recovery changes, sensitive credential disclosure/export, full node restoration, management/firewall changes risking lockout, NPMX membership and authority transitions, and software update/rollback/reinstall. Enforce the recent-authentication requirement server-side in addition to the underlying role and operation authorization. Exact action-level inventory and scope boundaries remain OPEN; do not extend elevation to routine actions without justification and approval. | Exercise each approved sensitive operation with absent, expired, valid and out-of-scope elevation and with insufficient roles; verify real server-side rejection or authorization, including direct API calls and attempted bypasses. Qualify the final endpoint/action matrix. |
| ADM-021 | Sensitive-action reauthentication MUST verify the account's password and its enrolled or explicitly required second factor where applicable. Users without enrolled or required TOTP MUST be able to reauthenticate with their password without being forced to enroll or activate a second factor. Preserve ADM-010–014, including two-factor disabled by default for every user and no bypass of an existing deliberate factor requirement. | Reauthenticate Administrator accounts with and without TOTP and under explicitly enforced policies; exercise incorrect passwords, invalid/replayed factors, canceled verification and unenrolled accounts. Verify actual operation authorization and no involuntary two-factor enrollment. |
| ADM-022 | Successful sensitive-action reauthentication MUST permit a short configurable reusable elevation window bound to the authenticated local session and authorized privileged-operation scope. Related authorized sensitive actions within that valid scope/window MUST NOT require another password prompt merely because they are separate actions. Elevation MUST NOT grant a role the account lacks, transfer to another session or node, or authorize unrelated out-of-scope operations. Exact duration, scope categories and freshness behavior remain OPEN. | Reauthenticate once, perform multiple related protected operations within the configured window, and exercise expiry, unrelated scopes, different sessions, different nodes and lower-privilege accounts. Verify actual authorization and absence of repeated unnecessary prompts within the valid scope. |
| ADM-023 | Elevation MUST expire and be revoked with applicable session logout/revocation, account disablement, privilege changes or authentication changes. Role checks, validated activation, explicit destructive-action/authority-change confirmations and existing recovery protections MUST remain independently enforced even during valid elevation. MUST NOT treat an elevated session as approval to execute an unconfirmed destructive operation. | Exercise elevation expiry, logout, session revocation, role changes, credential/factor changes, canceled confirmation and invalid configurations. Verify protected operations are denied or require fresh authorization as appropriate and no destructive operation proceeds merely because elevation is active. |
| ADM-024 | Sessions and elevation MUST remain node-local under NPX-027 and the approved independent administrative model. NPMX shared operations MUST carry trustworthy authorized attribution through the approved primary-coordinated contract without synchronizing login sessions or transferring elevation tokens as remote login credentials. Sensitive cluster operations MUST satisfy applicable authorization, elevation and explicit confirmation requirements. | Use distinct accounts and sessions on paired nodes; exercise ordinary shared edits, protected pairing/promotion, replay/forgery attempts, revocation and authority transitions. Verify actual authorization, independent local sessions and preserved cluster safeguards. |
| ADM-025 | Session/elevation handling MUST be bounded and resource-efficient within the approved single-container architecture and native performance budgets. Maintain accurate status and actionable errors without logging session credentials or creating an unbounded session store. No mandatory external identity/session service, separate authentication container, permanent elevation mode or per-operation password prompt policy is authorized. | Exercise concurrent sessions, expiry/cleanup, invalid authentication attempts, restart and resource pressure on supported platforms. Inspect runtime inventory, protected storage, actual resource bounds and native benchmark evidence. |

#### Scope, restrictions and operational implications

- Option A is approved. Mandatory fresh authentication for every sensitive action in B and absence of separate elevation in C are not approved.
- Routine authorized proxy/service workflows must not acquire elevation requirements merely for implementation convenience. Recent authentication is limited to defined sensitive operations, and related operations may reuse a valid, appropriately scoped window.
- Two-factor authentication remains disabled by default for every account and role under ADM-010. An explicitly enabled/enforced second factor must be honored during applicable reauthentication; elevation must not force otherwise optional enrollment.
- Explicit destructive-operation and authority-change confirmation remains separate from authentication, elevation, role authorization and validation.
- Exact idle and absolute session durations, browser persistence defaults, session and cookie/token mechanisms, session rotation/revocation timing, elevation duration and scope, sensitive endpoint inventory, account recovery and audit mechanics remain OPEN where material. The example 15-minute window is not an approved default.
- Preserve ADM-001–016, approved management transport and network restrictions, NPMX authority and independent administration, database/backup boundaries and native performance requirements.
- No application code, production sessions, credentials, roles, cluster state, deployments or runtime tests have been changed. Native constrained-hardware qualification remains outstanding.

#### Required verification

Qualify real local login and session lifecycle for every role, browser restart, configured idle/absolute expiry, logout, revocation, fixation/replay resistance, CSRF and direct endpoint authorization. Exercise ordinary workflows without repeated reauthentication, targeted sensitive-action verification with and without deliberately enabled TOTP, reusable elevation within its authorized scope/window, expiry/revocation and separate explicit confirmations. Qualify paired nodes with independent session ownership and trustworthy shared-operation authorization. Record actual protected operation outcomes, resource bounds and native performance evidence. Do not claim a session or elevation mechanism is secure or qualified merely because its interface is present.

### Q-057 — Emergency local administrative account recovery

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Authorized in-application recovery and local container-console emergency recovery. Authorized administrative recovery of another local account, existing TOTP recovery codes, and a documented first-party console command for deliberate recovery of an existing Administrator when no usable administrative account remains. Preserve application data, node identity, roles and deliberately configured authentication policy; revoke affected authentication state and record local audit evidence.
- B — Console recovery with optional offline browser recovery credentials. All of A plus independently provisioned, protected browser recovery material for use without console access.
- C — Custom account recovery requirements.

Advice presented: A uses the existing authorized host/container administration boundary without an additional browser-accessible emergency credential or mandatory external service. Console account recovery cannot independently repair an inaccessible host, broken network or unavailable/corrupted database.

#### Owner's verbatim answer

> Q-057 — My decision: Authorized in-application recovery and local container-console emergency recovery

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| ADM-026 | NPMi MUST support appropriately authorized in-application recovery/reset of another local account, subject to applicable role authorization, elevation and explicit confirmation. Preserve previously approved single-use TOTP recovery codes. MUST NOT disclose existing passwords or silently grant another role. | Exercise authorized and unauthorized account resets, applicable elevation, cancellation and recovery-code flows. Verify actual login, role preservation and protected credentials. |
| ADM-027 | If no usable Administrator remains, NPMi MUST provide a documented first-party local container-console recovery command for an operator with authorized host/container-console access to deliberately recover an existing local Administrator. Support password reset and explicitly requested necessary factor/policy recovery without requiring manual database editing, reinstalling NPMi or deleting persistent data. The exact command and protected secret-entry mechanism remain OPEN engineering details. | Exercise lost passwords, lost authenticators and last-administrator lockout on disposable installations with each supported database engine. Verify actual restored access, no manual database editing, no secret exposure in command arguments/logs and preserved persistent data. |
| ADM-028 | Account recovery MUST preserve the approved default-off TOTP policy and previously deliberately configured enforcement. MUST NOT silently disable node-wide enforcement or unrelated users' factors. Where deliberate enforcement applies, require restricted verified re-enrollment before granting ordinary administrative access after factor recovery. | Recover accounts with and without TOTP and with explicit enforcement enabled; verify actual authentication boundaries, required re-enrollment and preservation of unrelated security state. |
| ADM-029 | Successful recovery MUST invalidate affected sessions/elevation and superseded credentials or recovery material as applicable, and record local audit evidence without storing secrets. Recovery MUST NOT reset unrelated accounts, service configurations, certificates, node identity, NPMX roles or authority. No permanent bypass, universal recovery password, public unauthenticated reset endpoint or separate offline browser recovery credential is authorized. | Test stale sessions, prior passwords/factors, replay, unauthorized recovery, recovery during cluster operation and interrupted recovery. Inspect actual account state, local audit records, independent traffic and preserved cluster identity/authority. |
| ADM-030 | Console recovery MUST accurately report failure or unavailable prerequisites and preserve existing usable data. It MUST remain integrated into the approved single-container application without mandatory email/SMS, external identity or recovery services. Network reachability, database recovery and full node restoration remain distinct approved recovery paths. | Inject database unavailability and interrupted recovery, verify actionable errors and safe retry/recovery behavior. Inspect deployment inventory and actual service continuity; do not claim console recovery can repair inaccessible infrastructure or a corrupted database by itself. |

#### Scope and verification

Option A is approved; additional browser recovery credentials in B are not. Preserve ADM-001–025, NPX-027 and all existing recovery, security and performance constraints. Exact recovery implementation and database failure handling remain OPEN engineering details, subject to the approved requirements. Qualify actual account recovery, factor re-enrollment, session revocation, unauthorized attempts, interrupted recovery, preserved configuration and identity, and independent traffic on supported platforms. No implementation or runtime test has occurred.

### Q&A checkpoint after Q-057

Date: 2026-11-29
Status: APPROVED — owner instruction limiting the remaining Q&A.

Owner's verbatim instruction:

> Ok so we're done or there are more questions, you have 10 questions remaining max, get just the essentials

GOV-003 — Remaining Q&A MUST contain no more than ten owner decisions, including consolidated requirements approval. Ask only material product, architecture, scope or release decisions. Consolidate related matters; routine implementation, security safeguards and test fixture details that follow from already approved requirements are engineering responsibilities, not additional owner questions. Do not add optional enterprise features merely to fill the remaining slots. Preserve GOV-001, GOV-002 and every approved requirement; do not silently resolve material contradictions, expand scope, relax gates or begin implementation without consolidated approval. Record unresolved engineering choices and qualification blockers for subsequent design and verification; no approval is inferred for material changes. If fewer than ten decisions suffice, finish earlier.

Remaining sequence (planning organization, not preapproval of answers): Q-058 operational health/logging/audit; Q-059 integrated updater architecture; Q-060 distribution, verification and rollback; Q-061 UI structure; Q-062 full page design review; Q-063 existing installation migration; Q-064 Dynamic DNS; Q-065 notifications/integrations/companion scope; Q-066 final qualification and release gates; Q-067 consolidated requirements approval. Combine or omit redundant decisions if appropriate. No new optional feature is approved by this sequence.

### Q-058 — Operational health, logs and audit

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Integrated practical health, logs and audit. One operational area with actual component status, resource measurements, actionable failure details, a lightweight restricted non-sensitive health endpoint, bounded searchable operational logs and administrative audit history, configuration activation/recovery status, authorized supported retry/recovery actions and sanitized diagnostics export. Node-local, separate from analytics retention/clearing, configurable and bounded.
- B — Essential health and logs only, retaining previously approved status, recovery, attribution and required audit evidence without the consolidated searchable audit/diagnostics interface.
- C — Custom operational visibility requirements.

Advice presented: A permits routine diagnosis and supported recovery in the application without creating a monitoring platform, SIEM, remote shell or additional service. Routine implementation details are engineering responsibilities under GOV-003.

#### Owner's verbatim answer

> Q-058 — My decision: Integrated practical health, logs and audit

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| ADM-031 | NPMi MUST provide an integrated operational area reporting actual status of NGINX, Go administration/control plane, database, storage, firewall, NPMX, certificate renewal, updater and background tasks where applicable. Distinguish healthy, degraded, unavailable, disabled and unknown states as appropriate; show actionable failures, configuration activation and recovery status, without claiming health from configuration alone. | Inject representative component, dependency, activation and synchronization failures; compare reported state with actual processes, effective configuration, traffic and recovery outcomes. |
| ADM-032 | Provide useful measured CPU, memory and storage information and a lightweight health endpoint without sensitive information, subject to appropriate access restrictions. Measurements MUST distinguish applicable container and host scope and remain bounded under the approved low-resource contract. | Compare reported metrics to independent measurements, exercise health endpoint authorization and failure states, inspect response payloads and measure resource overhead. |
| ADM-033 | Provide bounded searchable operational logs and administrative audit history recording applicable actor, action, time, node and outcome. Preserve trustworthy attribution for shared NPMX actions without copying local credentials or sessions. Operational logs and audit history MUST remain node-local, with configurable finite retention and separate lifecycle boundaries from analytics. Analytics clearing MUST NOT erase unrelated audit or operational evidence. | Exercise successful, rejected and failed operations, including secondary-originated shared edits, promotion, recovery and updates; inspect recorded outcomes, query/filter behavior, retention and separation from analytics clearing. |
| ADM-034 | Provide practical authorized retry/recovery actions for supported operations and sanitized diagnostics export. Respect approved roles, elevation, confirmation, validation and recovery boundaries. MUST NOT expose an unrestricted shell, arbitrary command runner, credentials, private keys, tokens or other protected secrets through diagnostics or ordinary log access. | Exercise supported retries and recovery after failure, unauthorized direct requests and diagnostics export with populated sensitive configuration. Verify actual outcomes, redaction and preservation of working service state. |
| ADM-035 | Health, logging and audit processing MUST remain integrated, resource-efficient and bounded within the single-container architecture and approved native performance gates. Failure of observability processing MUST NOT itself interrupt independent proxy traffic. No external monitoring service, SIEM, remote shell or separate operational service is authorized. | Inject log/storage failures and high event volume; measure actual traffic continuity, memory, CPU and storage growth, retention and recovery. Inspect deployment and runtime inventory. |

#### Scope and verification

Option A is approved; the narrower consolidated interface in B is not the selected scope. Preserve ADM-001–030, approved node-local state, analytics boundaries, management security, independent NGINX/Go operation and native performance requirements. Endpoint paths, log format, specific finite retention defaults, measurement intervals, diagnostic fields and supported retry mechanisms are engineering details under GOV-003, not new product decisions. Qualify real failure injection, bounded logs/audit, authorization, redaction, actual recovery and traffic continuity. Native hardware and performance qualification remain outstanding. No application code, production configuration, deployment or runtime tests have changed.

### Q-059 — Integrated software updater and container replacement

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Integrated updater with temporary replacement handoff. Settings → Update performs preflight and prepares a recoverable transaction, then arranges actual image replacement through explicitly authorized Docker management access. A short-lived, purpose-limited replacement helper may survive the old container stopping, complete the replacement, verify startup, and recover or roll back as required. Remove the helper after completion or bounded recovery. No permanent sidecar or recurring manual host commands.
- B — Integrated update preparation with manual container replacement. UI prepares the update, but the operator must perform an external host/Compose replacement action for each update, rollback or reinstall.
- C — Custom updater architecture.

Advice presented: A satisfies complete UI-driven updates and the permanent single-container requirement, provided the temporary maintenance mechanism and Docker authorization boundary are securely implemented and qualified. Unrestricted default Docker socket access is not approved. The lifecycle diagram was illustrative and did not select a specific helper implementation.

#### Owner's verbatim answer

> Q-059 — My decision: Integrated updater with temporary replacement handoff

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| UPD-001 | NPMi MUST provide integrated update, rollback and reinstall workflows through Settings → Update, completing actual authorized container-image replacement without routine manual host commands. The application MUST perform preflight checks and prepare a recoverable replacement transaction before stopping the active container. Restarting the same image MUST NOT be reported as an update. | Initiate each workflow from the UI on supported deployment types; inspect actual old and new image identities, running version, transaction outcome and absence of required manual steps. |
| UPD-002 | NPMi MAY use a short-lived, purpose-limited replacement helper solely to complete the authorized maintenance handoff, validate startup and perform bounded recovery. The ordinary runtime MUST contain exactly one NPMi application container. Temporary helpers MUST terminate and be removed after completion or bounded recovery; interrupted cleanup MUST be detected and safely resolved. No permanent updater sidecar, separate migration installation or recurring helper service is authorized. | Inspect container and process inventory before, during and after successful, failed and interrupted updates. Exercise bounded recovery and cleanup, including interruption of the helper itself; verify no helper remains as an ordinary running service. |
| UPD-003 | Image replacement MUST preserve supported deployment settings, mount sources and destinations, configured ports and network mode, credentials, persistent configuration and database, certificates, node identity and NPMX role/authority. Maintain the supported Docker/Compose lifecycle and prevent stale or incompatible deployment definitions from silently replacing the selected image with an unintended version. No automatic primary promotion or implicit data reset. | Qualify host/bridge, bind-mount/named-volume and supported Compose/installer deployments, including clustered nodes and supported database engines. Compare effective deployment configuration, image identity, data, certificate material and NPMX identities/roles before and after replacement, restart and subsequent supported Compose operations. |
| UPD-004 | Docker management authorization MUST be explicitly designed and narrowly scoped to necessary update operations where supported. Treat direct unrestricted Docker socket access as host-equivalent authority, not least privilege. Preserve DEP-050–055 and ADM-020–023; MUST NOT silently require unrestricted default Docker access, privileged containers or a permanent management service. If the constraints cannot be satisfied on a supported environment, document actual evidence and obtain explicit owner resolution rather than substituting routine manual replacement or weakening security. | Inspect actual management authorization and runtime privileges; exercise permitted replacement and denied unrelated management operations, unauthorized UI/API requests, elevation and confirmation. Qualify actual supported environments and document limitations and trust boundaries. |
| UPD-005 | The replacement transaction MUST survive the original application process stopping, report truthful progress and outcome, and support bounded recovery from interrupted handoff, failed image startup or failed health validation. Preserve recoverable application data and the previous known-good deployment as appropriate. Do not claim success until the intended replacement is verified; do not claim zero downtime on a standalone single-container replacement. Detailed artifact verification and rollback policy are addressed in Q-060. | Inject interruptions before/during/after handoff, failed starts, failed health checks and unavailable dependencies. Verify actual running image, data integrity, recovery, actionable status after reconnect and cleanup. Measure the maintenance outage and document actual outcomes. |

#### Scope and verification

Option A is approved. Manual replacement for ordinary updates in B is not approved. The temporary handoff is a bounded maintenance exception to the single permanent application-container rule, not permission for a second persistent service. Preserve LOCK-001/002/004–007, DEP-050–063, applicable NPMX, database, recovery and authorization requirements. Specific helper implementation, Docker authorization mechanism, transaction persistence, Compose reconciliation and cleanup mechanisms are engineering responsibilities under GOV-003. Actual feasibility and privilege-boundary qualification remain outstanding; do not assume Docker socket restrictions can be enforced by a read-only mount. No application code, release, production container, database or runtime test has changed.

### Q-060 — Update distribution, artifact verification and rollback

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED.

#### Question and options presented

- A — Stable-first distribution with optional prerelease channel, verified artifacts and automatic failed-update recovery. Official prebuilt multi-architecture GHCR images, versioned releases, stable default, explicit prerelease opt-in, manual and bounded automatic checks/notification, release notes, compatibility and progress reporting, explicitly initiated installation/reinstall/rollback, trusted artifact provenance and immutable digest verification, recoverable pre-update state, bounded automatic recovery on failure, safe eligible rollback, independent node updates and mixed-version compatibility safeguards.
- B — Stable-only distribution with the same verification and recovery functionality, without a selectable prerelease channel.
- C — Custom update distribution requirements.

Advice presented: A supports deliberate testing without placing production installations on experimental releases. Automatic checking and failed-update recovery do not imply automatic installation. Rollback must account for persistent-data compatibility, not simply start an older image against a newer incompatible schema. No particular signing system, release automation tool, exact tag convention or check interval was selected.

#### Owner's verbatim answer

> Q-060 — My decision: Stable-first distribution with optional prerelease channel, verified artifacts and automatic failed-update recovery

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| UPD-006 | NPMi MUST distribute official prebuilt, versioned multi-architecture application images through the project's GHCR distribution, covering all approved architectures subject to native qualification. Stable MUST be the default update channel; a separate prerelease channel MUST require explicit operator opt-in. Prereleases MUST NOT be presented as ordinary stable updates or silently selected when stable artifacts are unavailable. Preserve the portable single-container image contract and absolute prohibition on GitHub Actions. | Verify actual published image manifests, supported architectures, immutable digests, channel metadata, release identities and selection from real stable and prerelease installations. Test unavailable and malformed channel metadata. Inspect release/build procedures for compliance with LOCK-002. |
| UPD-007 | Settings → Update MUST provide current and available version/channel information, release notes, manual checks, bounded automatic background checking/notification, check status, compatibility/preflight findings, actionable progress and accurate errors. Background checks MUST NOT authorize installation. Updates, reinstall and deliberate rollback require explicit authorized initiation and applicable elevation/confirmation. Unattended installation by default and automatic cluster-wide updates are excluded. | Exercise check success, unavailable registry/network, malformed release data, concurrent requests, stale metadata, authorization and cancellation before activation. Verify no unsolicited replacement, truthful status through reconnect and bounded check resources. |
| UPD-008 | Before activation, NPMi MUST verify trusted release provenance/authenticity, immutable target image digest, target platform compatibility and applicable version/migration prerequisites. An unsigned checksum supplied alongside an otherwise untrusted artifact MUST NOT alone establish authenticity. Fail safely on invalid, unverifiable, incompatible or unsupported artifacts rather than silently substitute a different image or disable verification. Exact signing/trust-root and metadata implementation are engineering responsibilities. | Test authentic and tampered release metadata/artifacts, substituted digest, incompatible architecture/version, unavailable trust material and applicable migration prerequisites. Inspect actual verification path and running digest; demonstrate rejection before replacing the working deployment. |
| UPD-009 | Before replacement or persistent-state changes, preserve a recoverable known-good image/deployment and consistent recovery material appropriate to the operation and supported database engine. Preflight MUST account for storage, recoverability, version/schema compatibility and deployment requirements; block unsafe activation with actionable diagnostics. Preserve approved credentials, mounts, certificates, node identity/roles and local/shared data. | Exercise real updates with supported database engines and deployment combinations, insufficient storage, failed preflight and incompatible migration prerequisites. Verify recoverable image/deployment identity, consistent data recovery evidence and unchanged working service when preflight fails. |
| UPD-010 | On failed replacement, startup or post-update health validation, NPMi MUST automatically attempt bounded rollback/recovery when the previous known-good deployment and matching recoverable data state can safely be restored. MUST NOT blindly downgrade an incompatible database, silently discard accepted configuration changes, repeatedly restart indefinitely or report success without verifying actual running version, applicable component health and service/data integrity. Report unresolved recovery limitations and actionable exceptional emergency steps. | Inject failed image startup, migration, database access, health checks and interruption at each material transaction boundary. Verify actual recovered image/data, traffic and management state, bounded recovery, truthful failure reporting and temporary helper cleanup. Test a case where automatic rollback cannot safely proceed. |
| UPD-011 | Provide explicitly initiated UI rollback and reinstall of eligible verified versions, with compatibility and recoverability checks and applicable authorization. Rollback availability MUST reflect actual compatible recovery material and data/schema state rather than imply that every historical version is safe. Reinstall MUST NOT implicitly reset persistent configuration or credentials. | Execute real eligible rollback and reinstall operations; compare image identities, persistent data and deployment configuration. Reject unsupported downgrade, missing recovery material and unauthorized attempts. Verify preserved data and accurate outcomes. |
| UPD-012 | NPMX nodes MUST remain independently updateable with their existing identity, role and authority preserved. Report actual peer/version compatibility and prevent unsafe mixed-version shared operations while preserving independent local administration and last known-good traffic to the extent supported. No automatic promotion, automatic cluster-wide replacement or mandatory fleet update coordinator is authorized. | Update primary and secondary nodes separately; exercise supported and unsupported mixed-version states, communication interruption and failed-update recovery. Verify actual role/identity, accepted/rejected shared operations, existing local traffic and truthful compatibility status. |
| UPD-013 | Release checks, verification, replacement, recovery and retained artifacts MUST remain bounded and integrated into the approved single-container architecture with only the authorized temporary replacement handoff under UPD-002. Maintain protected audit evidence and diagnostic status without logging secrets. Actual release delivery, native platform qualification and recovery evidence MUST precede claims of production readiness. | Inspect build/distribution and runtime inventory, update audit history and retained storage, measure check overhead and qualify real replacement/recovery on supported environments. Verify no GitHub Actions, permanent updater service or unauthorized privilege expansion. |

#### Scope and verification

Option A is approved. Stable-only UI distribution in B is not the selected policy. Explicit prerelease selection does not authorize unattended installation. Automatic failed-update recovery is required when demonstrably safe, not a guarantee that every failure or downgrade is recoverable. No unattended update scheduler, mandatory fleet orchestration or additional permanent service is authorized. Preserve UPD-001–005, LOCK-001/002/004–007, applicable deployment, NPMX, database, authorization and recovery requirements. Exact signing/trust architecture, metadata, bounded check schedule, retention, recovery transaction and health validation implementation are engineering responsibilities under GOV-003. Existing 1.x migration compatibility remains a separate material decision. The actual Docker authorization boundary, artifact trust mechanism, native hardware availability and release/rollback qualification remain unestablished. No application code, release artifact, production deployment, database or runtime test has changed.

### Q-061 — Administration interface structure and navigation

Date: 2026-11-29
Status: APPROVED — explicit owner decision, option A.
Implementation status: NOT STARTED.
Verification status: NOT TESTED (production implementation).

#### Question and options presented

- A — Familiar task-oriented horizontal navigation with grouped feature pages. Dashboard, Hosts (Proxy Hosts, Redirection Hosts, 404 Hosts, Streams), Access Lists, Certificates, Analytics, NPMX and Settings. Group operational and administrative settings within Settings or clearly labeled associated subnavigation. Preserve direct URLs, responsive compact navigation, discoverability and all approved features.
- B — Expanded horizontal navigation with dedicated operational destinations, giving firewall, health/logs and administration additional top-level navigation.
- C — Custom navigation structure.

Advice presented: A keeps the most frequently used proxy features accessible without unnecessary primary navigation density. The two illustrated navigation bars were information-architecture proposals, not final full-page approval.

#### Owner's verbatim answer

> Q-061 — My decision: Familiar task-oriented horizontal navigation with grouped feature pages

#### Binding requirements

| ID | Normative requirement | Acceptance evidence |
| --- | --- | --- |
| UI-001 | NPMi MUST retain the approved name, three-arrow routing logo and wordmark, graphite #1F2937, blue #0D6EFD, white #FFFFFF, surface #F3F4F6 and Inter typography with a horizontal graphite application header and blue active navigation. Preserve the established light/dark branding. Final full-page visual designs remain subject to Q-062 approval. | Compare the implemented pages and theme tokens with the approved visual assets and full-page review. Verify consistent typography, logo, colors, active navigation, states and responsive presentation. |
| UI-002 | Primary navigation MUST use the approved familiar task-oriented grouping: Dashboard, Hosts, Access Lists, Certificates, Analytics, NPMX and Settings. Hosts MUST expose Proxy Hosts, Redirection Hosts, 404 Hosts and Streams. HTTP protection must remain discoverable within applicable service configuration and analytics-assisted manual blocking. Settings MUST expose Update and the approved node-local infrastructure, security, operational and administrative features through clearly labeled destinations. Exact subpage grouping may be refined during approved full-page review without removing functionality. | Review complete route/feature mapping and exercise actual navigation to each approved feature. Verify Settings → Update, service editing and analytics-assisted blocking. Check direct links from relevant operational/status views. |
| UI-003 | Provide direct routes/deep links, accessible keyboard interaction and visible focus, role-aware navigation and an accessible compact navigation mechanism for narrow displays. The page must remain usable without document-level horizontal overflow; data tables may scroll within their own regions. Navigation visibility MUST NOT replace server-side authorization. | Exercise all routes, keyboard and mobile navigation, deep links, browser history, focus and relevant role permissions at representative desktop and mobile widths. Attempt direct unauthorized requests and verify backend denial. |
| UI-004 | Preserve straightforward immediate validated Save and Apply, actionable error and recovery states, and every approved feature. Do not introduce a generic dashboard-card-heavy redesign, unnecessary draft/apply workflow, redundant administrative subsystems or unapproved features through the page structure. Pending features such as Dynamic DNS MUST NOT become approved through provisional navigation. | Exercise representative approved workflows, validation failures and recovery on the actual application. Trace each destination to approved requirements; review visual and functional consistency against the owner-approved page design. |

#### Scope and verification

Option A is approved; expanded primary operational navigation in B is not selected. Preserve LOCK-003/006/008, FND-012–022, PRX-001–007, ADM-001–035 and all existing requirements. Exact production routes, form layout, component implementation and interactions remain engineering work within the approved design. No production implementation, release or deployment has been changed.

### Q-062 — Complete administration page design review

Status: REJECTED — owner explicitly rejected the original visual proposal; replacement review remains OPEN within Q-062. No visual approval or implementation authorization.

Review the full-page HTML design proposal, not a production implementation. The proposal reuses the established NPMi logo asset and dashboard composition, flat white workspace, graphite header, blue active controls and small diagonal corner accents, light-gray feature tiles, compact unboxed metrics, tables and health rows. Personality: practical, precise and familiar, drawing on the previously established NPMi reverse-proxy dashboard. Inter sans-serif with local system fallback in the standalone review; production local asset obligations remain unchanged. Approved palette and Q-061 horizontal grouped navigation are retained; darker blue #075BC9 is proposed for white-text control contrast, while #0D6EFD remains the signature accent. This contrast adjustment and detailed spacing/layout are subject to design approval, not silent changes to the approved palette.

Review artifact: NPMi-2.0-Q062-design-review.html
SHA-256: f0c61f9ac310ba43f8077baddcaf3a52ce7e045335301ef7fed677dbb9908061
Size: 189067 bytes.
Artifact supplied to the owner in the conversation; its exact bytes are not committed in this register. It is a standalone design-review document, not application code or release output.

Review inventory (69 hash-routed example screens):
- Dashboard.
- Hosts: proxy hosts, redirects, 404 hosts, streams, proxy create/edit, redirect/404/stream editors.
- Access Lists and editor; Certificates, issuance and import.
- Analytics: overview, trends, traffic breakdown, HTTP routes and route detail, live host traffic, TCP/UDP observations, request history, connection history, IP directory/detail, user-agent directory/detail, errors/security, blocking/enforcement, performance, proxy-host analytics and manual block review.
- NPMX: overview, pair/reconnect, authority transfer and reconciliation.
- Settings: general/listeners, firewall and exception, management TLS, default/error pages, health, logs, audit, users and account editor, authentication/session policy, database/storage, backups/create/restore, analytics retention, update/review/failed-update recovery.
- Account and TOTP enrollment; initial setup, sign-in, TOTP challenge, recovery code and elevation verification.
- Loading, empty, validation failure, page not found, management unavailable and public default page.

The review includes example data, editable form controls, grouped navigation, responsive menu, page selector and light/dark switch. Review controls deliberately do not perform real administrative operations. Example field values, data, future versions, timeouts, provider selections and UI copy MUST NOT be interpreted as new approved defaults, implementation mechanisms or verified runtime behavior. DDNS, notifications and companion features remain outside the review until separately approved. The review's hash routes are not a binding production URL convention. Authentication views are represented inside the review shell; production authentication must follow prior secure access requirements. A full production accessibility audit, state/permission matrix, final visual comparison on actual installed application and backend functionality remain untested. Standalone font availability depends on the reviewing system.

Verification performed on the review artifact only: loaded its exact HTML into Chromium via Playwright set_content because the environment blocked file/HTTP navigation; exercised all 69 routes at 1440px and 360px viewport widths (138 route/width checks), no observed document-level horizontal overflow or JavaScript page errors; tested responsive menu, theme switch, page selector and simulated form submission. Inspected desktop dashboard screenshot. Direct file opening in the target user's browser and production accessibility/operations remain unverified. No runtime implementation or benchmark has occurred.

- A — Approve this full-page visual direction and page organization as the design baseline, subject to implementation of all prior binding requirements. Do not approve synthetic data, unapproved settings/defaults or unimplemented functionality merely because they appear in the preview.
- B — Revise the design using specific owner feedback before approving Q-062. Corrections remain within this same design-review decision; no new feature scope is implied.
- C — Reject the proposed design baseline and provide the visual changes required, while preserving all previously approved functional and branding constraints unless explicitly amended.

Advice only: approve A only if the actual reviewed design matches the desired established concept. The owner's visual review is the approval gate; the assistant's layout decisions and browser checks are not owner approval. Revise rather than proceed if the owner finds a mismatch. No implementation is authorized until consolidated requirements approval.

Acceptance criteria: approved review artifact/version and owner feedback recorded; trace all approved features and meaningful states to implemented pages, confirm responsive and role-appropriate navigation, accessible interactions, consistent approved visual identity, real backend authorization, validation and recovery. Qualify the production application separately; the mockup is not evidence of functioning proxy, update, security or data operations.

#### Owner's verbatim answer — original proposal rejected

> Q-062 — My decision: Reject the proposed design baseline
> Additional binding requirements: too bulky and "wannabe high tech"

#### Binding design correction

UI-005 — The original Q-062 design proposal MUST NOT be adopted as the visual baseline. The replacement MUST be compact, restrained and practical rather than bulky or artificially high-tech. Preserve the previously approved NPMi visual identity, grouped horizontal navigation, functional scope, responsive accessibility and security requirements. The owner's rejection does not authorize changing the product architecture, removing features, or substituting a different logo or brand. Concrete visual treatments remain proposals until explicitly approved.

Acceptance evidence: owner review of a revised complete page design, consistent compact spacing and typography, restrained visual hierarchy, readily usable forms/tables, and preservation of all approved routes/features. No production implementation or visual approval has occurred.

#### Compact revision 2 — PROPOSED; Q-062 remains OPEN

Review artifact: NPMi-2.0-Q062-compact.html
SHA-256: 32e2ed10584914474cdb1109494e9290bf054ccf2fdfa5156a20631e89c44b4f
Size: 180369 bytes.
The exact artifact is supplied in the conversation; its bytes are not committed in this register.

Design brief: practical, understated, familiar; reference: conventional NPM-style administration interface. Preserve the exact prior logo asset and existing approved graphite #1F2937, signature blue #0D6EFD, light surface #F3F4F6, white #FFFFFF and Inter typography with system fallback in the prototype. Keep the proposed darker control blue #075BC9 for white-text contrast pending approval. Use a 52px desktop horizontal header, 14px base type, 23px page headings, 16px section headings, 32px desktop controls, nominal 36px table rows, 4px control corners, 20px/24px workspace padding, text-only main navigation, flat compact summary strip with dividers, plain health rows, thin table separators and restrained unfilled line charts. Remove oversized feature icons, decorative corner wedges, large tiles, unnecessary rounding and inflated spacing. Mobile controls and wrapping retain practical usable sizing. Theme switch and review selector are prototype controls, not additional product navigation. CSS tokens encode the proposed design. The existing 69 review routes, forms and synthetic data are retained without adding feature scope; the preview is not a complete backend or evidence that all approved production features work.

Verification of revision only: actual Chromium/Playwright set_content execution, all 69 routes at 1440px and 360px (138 route/viewport checks); a mobile dashboard overflow caused by an absolutely positioned screen-reader-only table label was found and corrected by containing its positioning within the scroll region. Final checks found no document-level horizontal overflow or JavaScript page errors. Responsive navigation, theme switch, page selector and simulated form submission were exercised. Desktop and mobile dashboard screenshots inspected. Production accessibility, exact font availability, complete interaction/permission states and real operations remain unqualified. No production code, release or deployment modified.

Options:
- A — Approve compact revision 2 as the full-page visual direction and organization, subject to all prior approved requirements; example values and mock operations do not become approved runtime settings or implementation evidence.
- B — Require further revision within Q-062; provide concrete feedback.
- C — Reject compact revision 2; retain all prior branding and functional approvals while revising the visual proposal.

Advice only: review the actual compact HTML rather than approve a description. No choice is preselected. No implementation is authorized until consolidated requirements approval.

Q-062 remains decision 5 of the maximum ten after Q-057. Design correction stays within this decision; no additional substantive question is introduced. Commit and verify the owner's approval before proceeding to Q-063. Five owner decisions maximum after Q-062, including final approval.

#### Owner's verbatim answer — compact revision 2 not approved

> Q-062 — My decision: Require further revision within Q-062
> Additional binding requirements: I never used the words compact. I explictly said it was trying to be too high tech. I do not like this design direction at all, further more, this is locked in dark mode, even if I try to use light mode.

Status: revision 2 REJECTED as visual baseline; Q-062 remains OPEN. The previous assistant incorrectly interpreted the owner's feedback as a compactness requirement. The compactness language in UI-005 is superseded by UI-006 below; retain the original record for traceability. No dimensions, density targets or compact styling are owner-approved merely because they appeared in revision 2.

| ID | Binding requirement | Acceptance evidence |
| --- | --- | --- |
| UI-006 | The revised visual direction MUST avoid an artificially high-tech appearance and the rejected visual designs. Do not substitute an unrequested compactness requirement for that feedback. Preserve the approved name, logo, visual identity, grouped horizontal primary navigation and functional scope. A replacement design requires explicit owner approval. | Owner reviews the actual replacement page designs; confirm no unapproved density restriction or change to existing functionality and navigation. |
| UI-007 | Light and dark presentation MUST be genuinely selectable. Explicit light selection MUST render the light interface rather than remain locked in dark presentation. Theme controls MUST reflect and modify a consistent effective theme across pages. Verify actual rendered backgrounds, text and inputs, not merely the selected label. | Exercise light → dark → light from each applicable theme control on desktop/mobile, including a dark OS preference; inspect rendered colors and readable states and verify theme persistence behavior as appropriate in production. |

#### Traditional revision 3 — PROPOSED; Q-062 remains OPEN

Review artifact: NPMi-2.0-Q062-traditional.html
SHA-256: 434e1e133d49f707342ab50f879d1521abde2fa3775f7c8efa3868b018427e5c
Size: 182344 bytes.
The exact artifact is supplied in the conversation; its bytes are not committed to this register.

Design brief: straightforward, conventional, professional; reference: traditional web hosting administration panels. Preserve exact established NPMi logo asset, #1F2937 graphite header, #0D6EFD signature blue, #F3F4F6 light workspace, #FFFFFF surfaces and Inter sans-serif with local system fallback in the standalone preview. The #075BC9 control blue remains a proposed contrast adjustment, not a silently approved palette change. Replace the dashboard feature strip and large metric presentation with conventional service summary tables, traffic statistics in ordinary label/value rows, recent hosts and plain health information. Use conventional white work areas on a light gray canvas, restrained borders, 4px corners, 64px header, 15px base type, 27px heading, 38px desktop controls, 44px nominal table rows and 18–24px section spacing/padding; these are proposed design values, not owner-mandated compactness. Keep seven approved horizontal primary destinations. Propose a left-hand secondary menu for longer Settings/Analytics groups and horizontal secondary links for shorter groups; responsive menus retain access on narrow displays. Use a conventional separate authentication layout without ordinary main navigation. The same 69 review routes and example data are retained; no new product capability is approved.

Theme correction: one explicit root-level theme state, synchronized between the review selector and General Settings selector. Normalize theme values to prevent capitalization mismatch. Default preview opens in light mode even when Chromium reports a dark system preference; explicit selections update document color-scheme and actual surface/text colors. The preview's initial theme is not approval of an unasked production preference/persistence policy. Browser forced-dark extensions or the owner's actual browser configuration cannot be verified here; the original reported failure on that browser is not claimed reproduced. A disconnected settings selector in the prior artifact was confirmed by inspection. The new selector capitalization bug was caught and corrected during testing.

Verification of final revision artifact: actual Chromium/Playwright set_content execution (direct file navigation was blocked in this environment); all 69 unique routes at 1440px and 360px, light and dark (276 route/width/theme checks), zero observed document-level horizontal overflow and JavaScript page errors. With a dark system color-scheme preference, measured light body/workspace rgb(243,244,246) and dark rgb(23,27,32), with matching computed theme and text colors; verified light→dark→light through both selectors and synchronized values. Exercised responsive navigation and simulated form submit. Inspected desktop dashboard and corrected desktop mobile-menu visibility and incidental main-focus outline. Production backend, accessibility, exact font availability, actual browser extension behavior and deployment remain unqualified. No production code, release or deployment modified.

Options:
- A — Approve traditional revision 3 as the full-page design baseline, subject to all previously approved requirements. No synthetic data or example operations become approved runtime defaults or functionality.
- B — Require further revision within Q-062, with owner feedback.
- C — Reject traditional revision 3, preserving previously approved branding and functional requirements.

No option is preselected. Q-062 remains decision 5 of the maximum ten remaining after Q-057. Design revision is not an additional substantive owner decision. No implementation is authorized. Commit and verify explicit visual approval before proceeding to Q-063; five owner decisions maximum after Q-062, including final approval.

#### Owner's verbatim answer — traditional revision 3 requires workflow changes

> Q-062 — My decision: Require further revision within Q-062
> Additional binding requirements: I'm only not rejecting this because I like some aspects of this template, but not all. Where are the modals? Where is the simple setup that allows user friendly management, and then the "advanced" toggle to allow more advanced setup.

Status: REVISION REQUIRED; Q-062 remains OPEN. The owner has indicated partial preference for aspects of revision 3, not approved its visual baseline or specified which aspects are final. Preserve the traditional template as the working proposal while correcting management workflows; do not interpret partial preference as complete approval.

| ID | Binding requirement | Acceptance evidence |
| --- | --- | --- |
| UI-008 | Ordinary add/edit management workflows MUST use practical modal dialogs where appropriate, retaining the originating management page rather than requiring navigation through dedicated full-page editors for every routine action. Dialogs MUST provide clear headings, accessible focus/keyboard handling, usable responsive layout and explicit Save and Apply/cancel controls where applicable. Preserve required validation, failure visibility, deliberate destructive-operation confirmations and existing authorization/elevation boundaries. Do not dismiss a dialog before a requested activation succeeds or silently discard user input on failed validation. | Exercise actual routine create/edit workflows, modal opening/closing, focus return, Escape, mobile layout, validation and failed activation with retained values; verify actual backend authorization and independently required confirmations. |
| UI-009 | Ordinary configuration MUST present a user-friendly simple setup first, with an explicit Advanced toggle to reveal applicable additional options rather than overwhelm the user with all possible settings. Preserve every approved capability; revealing/hiding advanced controls MUST NOT silently reset their values, remove existing advanced configuration, bypass necessary validation or conceal security-critical requirements. Use applicable conditional fields for choices that require additional configuration. The exact simple/advanced field grouping remains part of the design proposal until approved. | Create and edit representative services with basic settings alone, reveal advanced options, change and hide/reopen them, verify values and actual effective configuration, exercise existing advanced configuration and actionable validation. Qualify guided first-run setup and applicable conditional settings. |

#### Modal workflow revision 4 — PROPOSED; Q-062 remains OPEN

Review artifact: NPMi-2.0-Q062-modal-workflows.html
SHA-256: f61c69c27557c2892aa73e4c93ce05ba8e4b732091515894d8a1f4867e6e2bf4
Size: 196205 bytes.
The exact artifact is supplied in the conversation, not committed as production code.

Targeted revision of traditional revision 3: retain existing logo asset, palette, typography, page structure, grouped navigation and light/dark behavior. Preserve all 69 review routes. Introduce conventional native dialog presentation for 18 existing editor/review routes: proxy add/edit, redirect, 404, stream, access list, certificate issue/import, HTTP block review, pairing, promotion, firewall exception, user edit, TOTP enrollment, backup creation, restore, update review and administrator verification. Each has a direct review route with a relevant background page. Modal dimensions (760px maximum desktop width, 6px radius, viewport-constrained scroll region) are proposed, not binding owner-specified values. Retain standalone login and initial setup and full-page settings where appropriate. No new product capability, frontend dependency or backend implementation is authorized.

Proxy simple mode presents domain, scheme, forward destination, Access Lists (unordered removable selections consistent with PRX-082), WebSocket/enabled controls and certificate/Force SSL. The explicit Advanced toggle exposes optional upstream pools/checks, locations, traffic protection, upstream TLS and detailed connection/NGINX fields. Stream and redirect/404 forms separate ordinary and optional settings. General settings display ordinary preferences and management trusted CIDRs before advanced deployment/listener settings; database connection fields appear for a selected external engine and certificate DNS-provider fields appear for DNS-01. First-run setup retains explicit trusted-network selection and does not force two-factor enrollment. Sample values and proposed field grouping are design material only; the preview does not establish new production defaults or implement a complete permission/validation/state matrix. Existing mandatory security constraints remain binding.

Verification of exact final artifact: Chromium/Playwright set_content; 69 routes at 1440px and 360px in light and dark, 276 route/width/theme checks, including 18 modal routes, with no observed document-level or modal outer-width overflow or JavaScript page errors. Exercised modal opening from Proxy Hosts, basic field entry, Advanced expansion/collapse and retained directive value, simulated valid submit with dialog remaining open, Escape and focus return to the add link, DNS-01 conditional fields, external database conditional fields, both theme controls, multi-selection/removal of access-list tags and expanded advanced mobile dialog width/scroll-region checks. Inspected desktop basic modal screenshot before final access-list layout adjustment. Mock Save and Apply does not perform real validation, persistence or activation; the actual user's browser, all individual field combinations, complete accessibility compliance, complete CRUD and recovery behavior and production backend remain unqualified. No production code, release, deployment or data has been changed.

Options:
- A — Approve modal workflow revision 4 as the visual direction and page organization, subject to full implementation of all binding requirements; examples and simulated operations do not approve runtime defaults or demonstrate real functionality.
- B — Require further revision within Q-062, with owner feedback.
- C — Reject modal workflow revision 4, preserving all prior binding requirements.

No option preselected. No claim that the owner has approved the earlier traditional template in full. Q-062 remains decision 5 of the maximum ten after Q-057; design revisions are within this decision. Five substantive decisions maximum after Q-062, including consolidated approval. No application implementation is authorized.

## Final owner approvals — Q-062 through Q-067 (2026-11-30)

This section supersedes the historical OPEN status of the decision register and the earlier rejected or provisional Q-062 design reviews. Q-001–Q-061 and their explicitly approved clarifications remain authoritative. No earlier proposal or example data becomes binding through this closure.

### Q-062 — Final visual review
Owner's verbatim final answer: “acceptable. Proceed.”
Status: APPROVED. The reviewed NPMi-2.0-Q062-revision-9.html is the binding visual reference; its geometric NPMi wordmark replaces the earlier arrow logo in LOCK-003. Preserve approved palette, navigation, NPMX presentation and all existing approved functionality. Prior owner corrections are binding: no active-navigation underline; restrained 1.x-style rounding; real hostname tags; simple-first modal management with Advanced toggle; inline certificate creation inherits hostname tags and default ACME email; HTTP-01 by default for ordinary names, DNS-01 for wildcards; renewal and agreement controls not repeated; visible multi-backend/upstream mode; 1.x updater layout with progress, channels, status and maintenance controls. Preserve prior security and operational requirements. Production comparison and browser qualification remain outstanding. Prototype sample data is not approved as runtime defaults. The accepted artifact must be retained verbatim before visual implementation.

### Q-063 — Migration
Options A fresh only, B manual migration utility, C seamless in-place upgrade. Owner's verbatim answer: “C”.
Status: APPROVED. MIG-001: migrate supported 1.x installations in-place via existing Settings → Update, preserving hosts, upstreams, redirects, 404 hosts, streams, certificates/keys/renewal/DNS credentials, users/permissions/authentication, access lists, firewall policies, NPMX identity/peer/sync state, database configuration, custom pages and settings. Preserve container names, ports, volumes and deployment paths. Validate before activation, automatically restore working 1.x on migration or health failure. Support clean installation and AMD64/ARM64 migration qualification; this does not narrow the previously approved five-architecture scope. No mandatory extra permanent container or manual migration commands for supported ordinary upgrades. Evidence: legacy fixture inventory and before/after equality, live routing and rollback failure injection, existing and fresh installation tests.

### Q-064 — DDNS
Options A external only, B basic integrated common providers, C advanced independent multi-provider profiles. Owner's verbatim answer: “B to start C for the future.”
Status: APPROVED B, C DEFERRED. DNS-001: basic integrated DDNS, disabled by default, common providers, protected credentials, configurable interval, manual update and truthful status. Advanced multi-profile management is future scope and must not delay 2.0. Do not infer the full option C provider list or additional features as mandatory for B. Evidence: supported provider tests, credential security, change detection, status and disabled-default tests.

### Q-065 — Notifications
Options A in-app only, B in-app plus optional outbound integrations, C comprehensive rules/routing/escalation. Owner's verbatim answer: “B, make sure monita is one of them.”
Status: APPROVED. NTF-001: integrated notification center plus optional SMTP, webhooks, Discord, Telegram, ntfy and first-class Monita (URL, authentication, channel selection, test). Selectable events: certificate failure, backend unavailable/recovered, software update availability/failure/rollback, NPMX failure, DDNS failure, critical health; duplicate suppression, rate limits, test notification, disabled external destinations by default. No mandatory additional container or companion. Evidence: provider contract and actual delivery tests, event selection, failure and rate-limit tests, disabled-default tests.

### Q-066 — Qualification
Options A standard functional, B automated/security, C comprehensive plus real deployment and migration. Owner's verbatim answer: “c”.
Status: APPROVED. QA-001: unit, integration and browser tests; native platform and architecture qualification (including AMD64, ARM64 and Raspberry Pi Zero 2 W; prior five-architecture requirements remain intact); fresh/migration, SQLite/MySQL/MariaDB, NPMX, upstream, certificate/wildcard, firewall, authorization, updates/reinstall/rollback/interruption, backup/restore, resource and accessibility tests. Scan dependencies and vulnerabilities; no known high or critical vulnerabilities at stable release, no incomplete features represented as functional, no Actions. Actual evidence required; no release until all binding qualification obligations satisfied.

### Q-067 — Consolidated approval
Options A accept/freeze/authorize engineering, B corrections. Owner's verbatim answer: “A”.
Status: APPROVED. Requirements frozen and implementation authorized on 2.0. Individual approved decisions take precedence over the high-level summary. No 1.x release, deployment or branch change is authorized.

### GOV-004 — Strict pre-implementation deviation approval
Owner's verbatim instruction: “I mean while developing, any departure at all must be flagged by you, to me, and presented to me in large can't miss text explicitly requiring my direct confirmation before deviating from it.”
Owner's subsequent confirmation: “Yes, with that said, lets begin development on 2.0”
Status: APPROVED, mandatory. Any departure, even minor, MUST be presented BEFORE implementation in a prominent “SPECIFICATION DEVIATION — YOUR APPROVAL REQUIRED” notice with requirement, proposed change, reason, impacts and alternatives. Affected work MUST remain blocked until explicit owner authorization. Silence, general continuation and technical convenience are not approval. Unaffected conforming work may continue. No retroactive disclosure in place of approval. Unresolved material implementation details remain subject to existing governance; no dependency is authorized merely by convenience.

## Current implementation authorization
Requirements phase CLOSED; engineering authorized. No release or production qualification is implied. Historical status labels and original wording are retained as decision history. Track implementation and evidence separately.


## GOV-005 — Conditional dependency approval (2026-11-30)

Owner's verbatim decisions:
> Those dependencies are approved, baring some major cve that introduces a major security issue.

> And that they are universal across operating systems.

Status: APPROVED CONDITIONALLY. The four previously proposed dependencies are authorized for their stated purposes only:
- github.com/mattn/go-sqlite3 — embedded SQLite.
- github.com/go-sql-driver/mysql — external MySQL/MariaDB.
- golang.org/x/crypto/argon2 — Argon2id password hashing.
- github.com/go-acme/lego — integrated ACME and DNS validation.

DEP-006–015 and Q-049 remain binding: common application source and full core functionality on all approved Docker targets, including linux/amd64, linux/arm64, linux/arm/v7, linux/ppc64le, linux/s390x, Docker Desktop Linux-container mode on Windows/macOS, compatible NAS environments, and approved low-resource reference hardware. No platform or architecture may be silently excluded. A compiler/toolchain specific to a target is not an application fork, but actual build and runtime qualification is mandatory. This approval does not introduce native non-container distributions or waive broader Docker portability requirements. A portability conflict requires owner resolution under GOV-004.

Select pinned maintained versions after checking upstream advisories, the resolved Go dependency graph, bundled SQLite C source/version and build flags, and container/toolchain vulnerabilities. No known high/critical vulnerability at stable release under QA-001; block adoption of versions introducing major security issues. Required transitive dependencies must be inventoried, security-reviewed and checked for portability; this is not blanket approval for unrelated new direct dependencies or features. No unapproved fallback library or architecture restriction. No GitHub Actions for owner builds/tests/releases.

Preliminary advisory review (not a completed dependency audit): Lego CVE-2026-40611/GHSA-qqx8-2xmm-jrv8 is high severity, patched in v4.34.0 on the v4 line; review current maintained major and all subsequent advisories before pinning. MySQL driver upstream releases include security fixes; review exact release and disable unnecessary local-file capabilities. SQLite core CVEs must be checked independently of the Go wrapper, including optional extensions. Go crypto and its resolved dependencies require current vulnerability review. CGO SQLite requires matching C toolchains; end users receive prebuilt images and do not compile source. References: https://github.com/go-acme/lego/security/advisories/GHSA-qqx8-2xmm-jrv8 ; https://github.com/go-sql-driver/mysql/releases ; https://sqlite.org/cves.html ; https://github.com/mattn/go-sqlite3 ; https://pkg.go.dev/golang.org/x/crypto/argon2 ; https://pkg.go.dev/vuln/ .

No exact dependency version, toolchain, transitive graph or native target has been qualified by this approval record. Implementation can proceed with conforming selections; any proposed deviation or necessary dependency substitution requires explicit owner approval beforehand.


## GOV-006 — Substantial cumulative engineering passes (2026-12-01)

Owner's verbatim instruction:
> this last pass is the exact type of energy I want locked in for every single pass. Consistent, substantial work on every single pass.

Status: APPROVED, mandatory engineering process. Pass 14 (e446c81c2d1b7d61bf3cf3666dd426428457d712) is the reference for the expected engineering effort, integrated implementation, real qualification and verified repository delivery, not a restriction to its particular subsystem.

- Each pass MUST prioritize substantial working implementation across related outstanding requirements, with functional integration rather than disconnected packages or documentation-only progress.
- Carry unresolved work from prior passes into the current pass. Address discovered defects and rerun affected tests within that pass wherever practical. An isolated success or a blocker affecting one subsystem is not by itself a reason to conclude the entire pass.
- Use the maximum practical execution budget available for productive engineering. No artificial minimum elapsed time, invented execution duration, or guarantee of a platform execution window.
- Prioritize workstreams below the owner's 70% minimum, then advance toward 90%, without treating estimated percentages as verified acceptance or waiving full release qualification.
- Execute broad regression and real integration tests wherever possible, verify exact changed sources and remote commit identity, and explicitly distinguish executed evidence from inspection, missing environment capability and outstanding qualification.
- Preserve existing GOV-004 and GOV-005, the approved design, all feature requirements, the single-container architecture and the prohibition on GitHub Actions. Unaffected conforming work continues while a genuine deviation decision or environmental blocker remains unresolved.
- Administrative acknowledgment, requirements logging and access checks do not count as engineering passes. No release or production deployment is authorized by this process instruction alone.
