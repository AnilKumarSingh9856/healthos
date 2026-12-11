# Build 00 checkpoint
Independent remote scaffold; reconcile with unpublished local work. Confidential product documentation stays private.

## Source implemented (not runtime verified)
- Native Go API and Docker, PostgreSQL and Kafka development infrastructure.
- pgx bounded pools, transaction helper, dependency-aware database readiness.
- Numbered SQL migration runner with checksum checks; synthetic outbox, inbox, effect and quarantine.
- franz-go producer/consumer, lease-based publication with bounded retries, duplicate-safe processing and manual offsets, worker executable and Compose profile.
- Synthetic verification scripts, readiness and event contract tests.

## Required before staging and Build 00 approval
Resolve and commit authentic go.mod/go.sum; verify pinned image digests and security, formatting/vet/race/build, Compose/SQL/broker and delivery verification, schema validation, migration rollback and recovery, adversarial tenant RLS, crash/rebalance/outage/replay tests, CI, threat model and identity ADR. No product data. No CORE-01 code before owner approval. Go module download/Docker unavailable in chat sandbox; no runtime success claimed. Main remains release-only.
