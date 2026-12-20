# ADR 0012 · Feature modules in a single Go API

Accepted for local development.

## Decision

Keep one deployable API and a manual composition root. Use nested Go internal packages to encapsulate each business module. Identity owns user identifiers and account lifecycle. It has no public operation yet. Add ports and adapters only for actual use cases. The process serves the existing health contract.

Use typed environment reads and standard library JSON logging through slog. Preserve the service, level, message and request correlation fields. Godotenv preserves explicit local file loading without changing process variables. Validator preserves existing address and configuration checks. Chi, pgx and google/uuid retain the reviewed routing, pool and [identifier](0011-identifiers.md) behavior.

## Storage and upgrade

Keep one PostgreSQL instance. The existing control and tenant databases have separate roles, connectivity restrictions and readiness checks. Consolidation would require a data transfer and a separate isolation review. Keep those boundaries intact. Identity owns the identity schema in the control database. Migration 0012 moves the existing relation and trigger function transactionally. A security-invoker view supports existing reads and inserts at healthos.users. Use identity.users for table-specific operations. Schedule the migration when an exclusive table lock is acceptable.

Only identity has business tables. The control application role retains SELECT and INSERT. Before introducing a second module, provision restricted grants for its own role and test denied cross-module access. No cross-module transactions exist. Review foreign keys, consistency and recovery before sharing a transaction. Avoid direct cross-module queries.

## Growth and security

Future native auth owns credentials and opaque database sessions. Access owns memberships and authorization policy. Authentication work requires reviewed Argon2id, random tokens with stored hashes, expiry, revocation, suspension checks, rate limits, enumeration defenses, secure cookies, CSRF defenses and safe audit events. These capabilities are pending. Keep protected routes unavailable until their controls are tested.

Scale stateless API replicas first and budget total pool connections across replicas. Run migrations once per deployment. For extraction, measure workload and ownership needs, replace the consumer's in-process adapter, and plan data transfer, retry safety and failure handling. Add durable messaging only for a demonstrated requirement under [ADR 0009](0009-cost-conscious-infrastructure.md). No distributed runtime or production release is approved.
