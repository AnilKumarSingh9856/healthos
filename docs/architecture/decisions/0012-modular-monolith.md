# ADR 0012 · Feature modules in a single Go API

Accepted for local development.

## Decision

Keep one deployable API and a manual composition root. Use nested Go internal packages to encapsulate each business module. Identity owns user identifiers and account lifecycle. Auth owns credentials and the local account endpoints. Add ports and adapters only for actual use cases. The process serves the existing health contract.

Use typed environment reads and standard library JSON logging through slog. Preserve the service, level, message and request correlation fields. Godotenv preserves explicit local file loading without changing process variables. Validator preserves existing address and configuration checks. Chi, pgx and google/uuid retain the reviewed routing, pool and [identifier](0011-identifiers.md) behavior.

## Storage and upgrade

Keep one PostgreSQL instance. The existing control and tenant databases have separate roles, connectivity restrictions and readiness checks. Consolidation would require a data transfer and a separate isolation review. Keep those boundaries intact. Identity owns the identity schema in the control database. Migration 0012 moves the existing relation and trigger function transactionally. A security-invoker view supports existing reads and inserts at healthos.users. Use identity.users for table-specific operations. Schedule the migration when an exclusive table lock is acceptable.

## Local registration transaction

Registration needs both writes to succeed or fail together. The alternatives considered were

| Boundary | Atomicity and ownership | Cost and extraction |
| --- | --- | --- |
| Application coordination with separate module pools | Two independent connections cannot share a local transaction. Sharing a broad role would expose credentials to Identity. | Distributed coordination adds recovery work. A broad role weakens isolation. |
| Restricted Identity database functions | One Auth connection could execute privileged operations without direct grants. | Privileged ownership, search path and execution grants need extra review. SQL functions also couple extraction to the database. |
| Narrow grants and module-owned Go contracts, selected | One Auth connection and transaction. Identity constructs and inserts through its own adapter. Auth inserts credentials. | No elevated functions. Extraction must replace the transaction and foreign key with a reviewed consistency and recovery design. |

The Auth application requests one atomic registration after hashing. Its PostgreSQL adapter owns begin, commit and rollback. Migration 0013 grants auth_app only insert on Identity id, public_id and status, plus credential column reads and inserts. This permits a compromised database role to insert account rows directly. It cannot read or update Identity or access the tenant database. Account lookups use the existing control pool through Identity. The control application cannot read credentials. The three API pools each allow eight connections. Budget 24 per replica before scaling.

An email conflict rolls back the new user and produces the same response as success. Concurrent duplicates are resolved by the unique index. Treat an ambiguous commit as a dependency failure. Retry registration with the same normalized email. Restore Identity and Auth together from a consistent control backup. No credential backfill or automatic association with legacy users is allowed.

## Development JWT amendment

Only the development container mounts registration, login and current account routes. Use synthetic accounts on loopback. Identity creates active users with UUIDv7 and continues to accept UUIDv4. Access retains future business authorization. No protected clinical, pharmacy or financial operations are authorized.

Opaque sessions support immediate individual invalidation through a database lookup. Local JWT verification avoids session storage and its lookup. Login and current-account retrieval still consult Identity for active status. Only one Go API issues and verifies tokens, so HS256 keeps key handling small. Every verifier can mint tokens. Reconsider asymmetric signing before adding independent verifiers. The pinned MIT-licensed golang-jwt v5 and BSD-licensed Go crypto and time packages add library maintenance and CPU or memory cost within the existing process. No service or subscription is added. Adapters isolate replacement.

JWTs contain issuer healthos-api, audience healthos-client, internal UUID subject, issue time and expiration. They are readable, including approximate creation time for UUIDv7. A 15-minute lifetime plus 30 seconds of validation leeway bounds ordinary replay to 15m30s from issuance on synchronized clocks. Reauthenticate after expiration. Client logout only clears local memory. Password changes do not revoke prior tokens. Suspension prevents subsequent eligibility checks from succeeding but cannot cancel in-flight requests or invalidate the signature. A stolen bearer can be replayed. Immediate individual revocation is unavailable. Revisit session choice, revocation and UX before public use.

Use explicit Authorization bearer headers and browser memory only. Never persist tokens in URLs or web storage. Active XSS can still steal them. No ambient authentication cookies or cross-origin access are enabled. Cookies would require CSRF controls and a fresh review. Require TLS outside isolated development.

## Local controls and recovery

Registration and login accept JSON up to 4096 bytes. Trim email, require printable ASCII and lowercase the whole address. Preserve password input up to 1024 bytes and require at least 15 characters for registration. Argon2id v19 uses 64 MiB, three passes, one lane, independent 16-byte salts and 32-byte outputs. The process allows two simultaneous hashes. Unknown accounts use a dummy hash. Generic responses reduce disclosure, though timing and testing a chosen password after registration can still reveal information. The in-memory limiter shares registration and login capacity. It allows bursts of 30 per peer IP and 10 per normalized email, refilling those amounts per minute. It caps entries at 4096 and fails closed when full. Restarts reset limits and replicas do not share them. Review abuse controls and availability before scaling.

Make generates missing local Auth secrets under ignored .secrets with owner-only permissions. Losing jwt_key invalidates previous tokens on recreation. Losing auth_app requires reprovisioning. Never reuse these secrets elsewhere. For planned rotation use a private Compose override to mount the previous 32-byte hex secret at /run/secrets/jwt_previous and set HEALTHOS_JWT_PREVIOUS_KID to its former ID (initially dev1). Replace jwt_key with a fresh 32-byte random hex secret, set HEALTHOS_JWT_KID to a unique ID and recreate the API. After 15m30s from last old issuance plus clock uncertainty remove the previous mount and ID and recreate again. On compromise stop affected issuers, remove the compromised key everywhere without overlap, investigate sanitized events, replace exposed material, restart and require login. Expiry alone cannot contain a compromised signer.

Public onboarding requires email verification and password recovery. Security, production, recovery and promotion gates remain open.

Scale stateless API replicas first and budget total pool connections across replicas. Run migrations once per deployment. For extraction, measure workload and ownership needs, replace the consumer's in-process adapter, and plan data transfer, retry safety and failure handling. Add durable messaging only for a demonstrated requirement under [ADR 0009](0009-cost-conscious-infrastructure.md). No distributed runtime or production release is approved.
