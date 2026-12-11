# Build 00 checkpoint
Independent remote scaffold; reconcile with unpublished local workspace before adopting. Confidential product documents remain local/private.

## Implemented source
- Native Go HTTP liveness, tests, nonroot Docker API build, loopback host binding.
- PostgreSQL 17.12 internal Compose service with named volume, health probe and local generated secret files.
- Explicit provisioning, separate control and tenant databases, separate migrator/runtime roles.
- Transactional 0001 bootstrap migrations and synthetic permission verification commands.
- No database connection from API yet; no readiness claim; no Kafka, general migration engine, worker, authentication or CI.

## Verification (required before staging)
Run the checks in docs/runbooks/local-postgres.md. SQL, Docker build, runtime and security behavior are unverified in the chat sandbox (no Docker/PostgreSQL). Do not treat the presence of test scripts as a passing test. Rehearse migration rollback and persistence before formal Build 00 approval. Verify image digests and OpenAPI.

Next: Kafka KRaft infrastructure, PostgreSQL client and actual readiness, migration tooling, outbox/inbox, worker, outage/replay tests, CI, identity ADR, threat model and formal gate. No CORE-01 or frontend yet. Main remains release-only.
