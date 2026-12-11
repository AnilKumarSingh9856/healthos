# Build 00 checkpoint
This is an independent remote scaffold; reconcile with the local workspace before using it as the project source of truth. Confidential product documents remain local/private.

Added native HTTP liveness, tests, Dockerfile and Compose API service. No database, Kafka broker, worker, identity provider, readiness, migration, or CI is implemented in this increment. The container port is 8080 and host mapping is loopback 18080; no external service dependency is claimed.

Verification required before staging promotion: Go formatting/vet/race/build on supported toolchain; Docker Compose config/build/up and HTTP smoke test; inspect nonroot container and graceful stop; confirm no private documents or secrets; validate OpenAPI. The cloud development sandbox lacks Docker and has older Go, so container verification remains pending.

Next: pin and verify PostgreSQL and Kafka images, isolated networks/volumes, least privilege, migrations, outbox/inbox, synthetic outage/replay tests and CI. Complete identity ADR and formal Build 00 gate before CORE-01. Main remains release-only.
