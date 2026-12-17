# Database and identifier standards

## Identifiers

Every externally addressable business resource has an internal UUID `id` primary key and, when its API contract requires one, an immutable unique `public_id varchar(32)`. [ADR 0011](../architecture/decisions/0011-identifiers.md) specifies UUIDv7 for new `users.id` values and preserves all existing UUIDv4 keys. UUIDv4 remains the default for other records. Public suffixes use 80 unbiased random bits and the shared prefix registry in `internal/shared/identifier`. Public IDs are lowercase `prefix-xxxxxxxxxxxxxxxx` using `0123456789abcdefghjkmnpqrstvwxyz`.

Use UUIDs for foreign keys, joins, and internal relationships. Use public IDs in external resource URLs and API DTOs. Do not treat opacity as authorization. Keep human-readable invoice, receipt, medical registration, and similar references separate from both identifiers. Do not add public IDs to internal identity mappings, contacts, sessions, login transactions, outbox/inbox, or migration records without a specific external resource contract.

Search parsing is performed in Go. Strict API parsing accepts canonical identifiers only. Manual search may trim whitespace, accept uppercase, and normalize the documented grouped form. Persist canonical lowercase values and query indexed columns using parameterized equality; do not wrap indexed columns in `LOWER` or `REPLACE`.

## Schema changes

Use new versioned additive migrations; never change checksums of applied migrations. Backfills must preserve UUID relationships and distinguish observed data from unknown historical events. Apply expand, backfill, verify, and contract steps; keep compatibility columns until consumers and replacement data are verified. Use native `uuid`, `timestamptz`, `inet`, and composite foreign keys where appropriate. Name uniqueness and check constraints so adapters can classify only the intended violation.

Give runtime roles only required table and column privileges. Do not grant unrestricted `UPDATE` or `DELETE`. Enforce immutable IDs and lifecycle constraints in both application/domain rules and database constraints or triggers. Use explicit transaction boundaries for multi-record identity, contact, lifecycle, and session changes. Back up and verify affected data before applying a migration; use forward repair once dependent data exists.

## Naming and times

Tables and columns use plural snake_case. Go exports use PascalCase and standard initialisms (`ID`, `UUID`, `API`, `HTTP`, `URL`). JSON uses snake_case. All timestamps are `timestamptz` and Go domain values are UTC. Resource paths are lowercase plural kebab-case.
