# Build 00 checkpoint
Independent remote scaffold; reconcile unpublished local code. Private product documentation stays outside public GitHub.

Source implemented: native Go API + health/readiness, Docker, PostgreSQL, Kafka KRaft, bounded Go DB pools, transactions, checksum-based numbered SQL migrations, synthetic RLS fixture, outbox/inbox, lease-fenced publisher, manual-commit consumer, duplicate-effect and quarantine tables, background worker, synthetic verification scripts and CI configuration. Threat model and CORE-01 boundary proposal recorded.

Verification not performed in chat: Docker/SQL/Kafka integration, Go 1.27.5 dependency resolution, gofmt/vet/race/build and security checks for the new code. go.sum not generated; CI lock gate requires it. CI run status must be checked. JSON syntax checks are not schema validation. Remaining gates: dependency locks, image digests/scans/SBOM, full OpenAPI and schema validation, crash-before-ack/outage/rebalance tests, migration rollback and backup restore, production readiness/security review, authenticated smoke against chosen test IdP, object store/fake email and owner approval. Synthetic RLS is not evidence of product tenant isolation; no live data. CORE-01 has design only pending approvals. No staging promotion or live release before checks.

## Library decision update
Chi v5.5.0 replaces ServeMux in the current HTTP transport; existing health/readiness endpoints remain standard http.Handler. Zerolog, Koanf, Validator and Godotenv are approved but integration is planned, not claimed implemented. The existing dependency lock and database/event integration failures remain blockers. See ADR 0007.

## Identity infrastructure update
Keycloak 26.8.2 approved and local Compose profile, dedicated database/owner, local secret generation, synthetic realm and discovery/JWKS verification scripts committed. Runtime verification and actual authenticated API flow remain pending. No CORE-01 product implementation or live users. See ADR 0008 and local-keycloak runbook.

## Cost-conscious architecture policy
ADR 0009 is owner-approved. Keep notification and workflow orchestration in Go, reuse existing PostgreSQL/Kafka/worker infrastructure, reserve provider adapters and tenant-managed account support for approved modules. No new runtime services, dependencies or paid connections added by this documentation increment. Existing CI, dependency lock, Keycloak runtime and Build 00 acceptance requirements remain unresolved.
