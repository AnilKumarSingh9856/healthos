# ADR: PostgreSQL development persistence
Status: proposed implementation; runtime verification pending.

Use the official PostgreSQL 17.12 Bookworm image (supported major until November 2029; official version/tag checked 2026-12-11). Pin the image digest after a successful registry pull. A single local instance contains healthos_control and healthos_tenant, with different owner/migration and runtime roles. Production placement, replicas, dedicated tenant databases, encryption, backup/recovery and RLS remain separate decisions.

Only PostgreSQL client tool jobs join the internal database network today. The API does not use database credentials or claim readiness. No database host port. Compose file-backed secrets are local development only; not a production secret manager. Generated credentials use OpenSSL, are never committed, and must be preserved alongside the development volume. Admin credentials are restricted to provisioning. Runtime accounts have CONNECT and schema USAGE only; grants to future tables must be explicit. Migration roles own their respective databases; never use them as API users.

Initial migrations are transactional, explicit and re-runnable for the fresh baseline. They do not constitute a general migration engine or checksum validation. Decide migration tooling, schema evolution and rollback rehearsal before product schemas. Database separation does not establish row-level tenant isolation: design composite keys, FORCE RLS, non-owner runtime roles, trusted transaction context and adversarial tests before tenant data exists.

Alternative: separate PostgreSQL containers for each plane. Deferred for lower local memory and operational cost. One local instance is a single failure domain.
