# ADR 0011: Internal UUIDs and immutable public resource identifiers

Status: approved for CORE-01 and future resource modules; user migration implementation in progress.

## Decision

Externally addressable HealthOS business resources use two identifiers with separate purposes:

- `id` is an immutable PostgreSQL UUID primary key generated as UUIDv4 in Go with `crypto/rand`. It is used for joins, foreign keys, and internal relationships.
- `public_id` is an immutable unique `varchar(32)` resource identifier. Users use the `usr-` prefix followed by 16 lowercase Crockford Base32 characters. The suffix contains exactly 80 bits from Go's `crypto/rand`, with unbiased bit extraction.
- User profiles support nullable middle, family, and preferred names so single-name users and international naming conventions are represented without fabricated values.
- Profile writes always use database compare-and-swap against the loaded version; clients can additionally send the returned version to reject requests based on stale profile data without breaking older PATCH clients.
- Human-readable business references such as invoice or receipt numbers are a separate future domain concern. They are not primary keys or public IDs.

The shared identifier package owns the approved prefix registry, UUIDv4 and public-ID generation, strict canonical validation, and tolerant manual-search normalization. Detail endpoints must normalize input in Go and use parameterized equality against an indexed canonical column. Randomness is not authorization: every operation still needs authentication, ownership, tenant and field authorization.

CORE-01 adds a public ID only to `users`. Sessions retain their existing UUID path identifier for compatibility and are documented as a temporary external identifier choice. Internal provider mappings, contacts, application sessions, login transactions, event envelopes and migration metadata do not receive redundant public IDs without a resource contract that needs them. No future domain table is created by this decision.

## Data and compatibility

Migrations 0005 and 0006 are additive and preserve user UUIDs, provider issuer/subject values, profile email columns, and existing records. Existing user public IDs are backfilled from the PostgreSQL system CSPRNG with 80 unconstrained bits and collision checks before uniqueness is enforced. Family name becomes nullable without changing existing values. The `GET /api/v1/me` response adds `public_id` while retaining the existing UUID `id` as deprecated compatibility data. Consumers can migrate to `public_id`; no existing field changes meaning in this increment.

For sessions with exactly one provider mapping, the migration records that mapping. Ambiguous sessions are revoked and require reauthentication. It never chooses an identity based on email, username, or display name. Verified provider emails are copied into contacts with provenance; because the prior schema has no verification timestamp, the migration timestamp records when HealthOS observed that verified state, not a fabricated historical time. Legacy profile/identity email columns remain until a separately reviewed contract migration.

## Consequences and operations

Public IDs are suitable for APIs and URLs, not secrets. Database unique indexes handle the rare generation collision; user creation retries only the named user public-ID constraint a bounded number of times. User UUID and public ID changes are rejected by database triggers and least-privilege grants.

Before applying the additive migration, take and verify a control-database backup. Apply using the existing migration runner, validate counts, IDs, contact provenance, session mapping/revocation, constraints and restricted-role permissions, then retain the backup until review. Roll back by restoring the pre-migration backup only before new application data depends on the new fields; otherwise use a reviewed forward repair. Never edit applied migration files or erase live data as an ordinary rollback.

## Scope boundaries

This ADR does not authorize user lookup/listing, administrative lifecycle endpoints, tenancy, membership, clinical-resource tables, identity linking, or business reference numbering. Public identifiers do not replace access-control checks. Follow PostgreSQL snake_case, Go initialisms (`ID`, `UUID`), JSON snake_case, lowercase resource paths, and canonical lowercase public IDs.
