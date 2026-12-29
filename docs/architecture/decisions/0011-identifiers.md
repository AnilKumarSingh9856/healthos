# ADR 0011: Internal UUIDs and immutable public resource identifiers

Approved. The 2026-12-17 amendment applies UUIDv7 exclusively to new user accounts.

## Decision

Externally addressable HealthOS business resources use two identifiers with separate purposes:

- `id` is an immutable PostgreSQL `uuid` primary key represented by `uuid.UUID` in Go. It supports joins, foreign keys and internal relationships. New `users.id` values use UUIDv7. Existing UUIDv4 user IDs are permanent. UUIDv4 remains the default elsewhere.
- `public_id` is an immutable unique `varchar(32)` resource identifier. Users use the `usr-` prefix followed by 16 lowercase Crockford Base32 characters. The suffix contains exactly 80 bits from Go's `crypto/rand`, with unbiased bit extraction.
- Human-readable business references such as invoice or receipt numbers are a separate future domain concern. They are not primary keys or public IDs.

The shared identifier package owns the approved prefix registry, UUIDv4, UUIDv7 and public-ID generation, strict canonical validation, and tolerant manual-search normalization. Detail endpoints must normalize input in Go and use parameterized equality against an indexed canonical column. Every operation still needs authentication and applicable ownership, tenant and field authorization, regardless of the identifier supplied.

## UUIDv7 for new users

The domain constructor uses the shared UUIDv7 generator. Retain existing UUIDv4 user keys. UUIDv7 exposes approximate creation time, so use the separate public ID externally. The database enforces public ID uniqueness, canonical format and immutability of both keys. Only the Go constructor selects the UUID version.
