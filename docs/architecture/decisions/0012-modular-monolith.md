# ADR 0012 · Feature modules in a single Go API

Accepted for local development.

## Decision

Keep one deployable API and a manual composition root. Use nested Go internal packages to encapsulate each business module. Identity owns user identifiers and account lifecycle. Auth owns credentials and the local account endpoints. Add ports and adapters only for actual use cases. The process serves the existing health contract.

Use typed environment reads and standard library JSON logging through slog. Preserve the service, level, message and request correlation fields. Godotenv preserves explicit local file loading without changing process variables. Validator preserves existing address and configuration checks. Chi, pgx and google/uuid retain the reviewed routing, pool and [identifier](0011-identifiers.md) behavior.

## Storage and upgrade

Keep one PostgreSQL instance. The existing control and tenant databases have separate roles, connectivity restrictions and readiness checks. Consolidation would require a data transfer and a separate isolation review. Keep those boundaries intact. Identity owns the identity schema in the control database. Migration 0012 moves the existing relation and trigger function transactionally. A security-invoker view supports existing reads and inserts at healthos.users. Use identity.users for table-specific operations. Schedule the migration when an exclusive table lock is acceptable.

## Local registration transaction

This section records the original migration-0013 registration boundary. Current email-first behavior is defined by ADR 0013: registration reserves a verification challenge and does not create an account; the transaction described here now applies when the user submits a new password to activate that challenge.

Registration needs both writes to succeed or fail together. The alternatives considered were

| Boundary | Atomicity and ownership | Cost and extraction |
| --- | --- | --- |
| Application coordination with separate module pools | Two independent connections cannot share a local transaction. Sharing a broad role would expose credentials to Identity. | Distributed coordination adds recovery work. A broad role weakens isolation. |
| Restricted Identity database functions | One Auth connection could execute privileged operations without direct grants. | Privileged ownership, search path and execution grants need extra review. SQL functions also couple extraction to the database. |
| Narrow grants and module-owned Go contracts, selected | One Auth connection and transaction. Identity constructs and inserts through its own adapter. Auth inserts credentials. | No elevated functions. Extraction must replace the transaction and foreign key with a reviewed consistency and recovery design. |

The Auth application requests one atomic registration after hashing. Its PostgreSQL adapter owns begin, commit and rollback. Migration 0013 grants auth_app only insert on Identity id, public_id and status, plus credential column reads and inserts. This permits a compromised database role to insert account rows directly. It cannot read or update Identity or access the tenant database. Account lookups use the existing control pool through Identity. The control application cannot read credentials. The three API pools each allow eight connections. Budget 24 per replica before scaling.

A credential uniqueness conflict during activation rolls back the user and returns the generic invalid-verification error. Treat an ambiguous commit as a dependency failure. After an uncertain activation try normal login before requesting a new registration. Restore Identity and Auth together from a consistent control backup. No credential backfill or automatic association with legacy users is allowed.

## Development email ownership amendment

Migration 0014 defers account creation. Auth accepts an email address and reserves a verification message. It creates no Identity record and stores no password at this point. The mailbox owner chooses the password in a separate POST. A GET only returns a static form. A browser fragment carries a URL-safe Base64 secret and the form clears the fragment immediately. No external assets, cookie authentication or public message retrieval are used.

Auth stores one internal UUIDv4 row per delivery reservation with the canonical address, SHA-256 digest of 32 random bytes, creation time and expiry. PostgreSQL time and recent rows determine cooldown and the rolling hourly quota. This avoids a mutable shared counter and protects valid links from unsolicited resends. Each registration removes at most 32 expired reservations older than 24 hours. No background process runs. Expiry is enforced even if cleanup has not run.

| Typed environment setting | Default | Allowed range |
| --- | --- | --- |
| HEALTHOS_VERIFICATION_TTL | 30m | 1m to 24h |
| HEALTHOS_VERIFICATION_COOLDOWN | 60s | 1s to 1h |
| HEALTHOS_VERIFICATION_PER_HOUR | 5 | 1 to 100 |

Set these on the development API container. Use the same policy for every replica. A per-address transaction advisory lock serializes reservation and activation. Registration commits before synthetic delivery. Failed attempts and crashes after reservation count against the allowance. Retry by registering after cooldown when quota permits. The generic 202 conceals suppression, duplicates and adapter failures. Private event categories distinguish delivery failures. A message could arrive after another link already succeeded. It is then unusable. Delivery has no durability guarantee and timing equivalence is unproven.

Verification looks up the digest before hashing, releases the connection, then rechecks and conditionally deletes the unexpired digest under the lock. Identity creates the new active user through its existing contract. Auth inserts the verified credential and removes sibling challenges in the same transaction. Failure rolls back all changes, including challenge consumption. Expired, consumed and superseded sibling links return the same 400. No automatic login occurs.

Legacy synthetic credentials stay unverified and reserved. Login and current-account retrieval require email_verified_at and active Identity status. Use a fresh synthetic address. There is no automatic account association, email takeover or legacy credential conversion. Keep Identity grants unchanged. The Auth role has no registration UPDATE grant. Only the synthetic mailbox stores raw delivery messages. Local file access represents control of every simulated mailbox. The operator must keep these files private and remove stale messages. This mechanism cannot establish real email ownership.

## Development JWT amendment

Only the development container mounts registration, login and current account routes. Use synthetic accounts on loopback. Identity creates active users with UUIDv7 and continues to accept UUIDv4. Access retains future business authorization. No protected clinical, pharmacy or financial operations are authorized.

Opaque sessions support immediate individual invalidation through a database lookup. Local JWT verification avoids session storage and its lookup. Login and current-account retrieval still consult Identity for active status. Only one Go API issues and verifies tokens, so HS256 keeps key handling small. Every verifier can mint tokens. Reconsider asymmetric signing before adding independent verifiers. The pinned MIT-licensed golang-jwt v5 and BSD-licensed Go crypto and time packages add library maintenance and CPU or memory cost within the existing process. No service or subscription is added. Adapters isolate replacement.

JWTs contain issuer healthos-api, audience healthos-client, internal UUID subject, issue time and expiration. They are readable, including approximate creation time for UUIDv7. A 15-minute lifetime plus 30 seconds of validation leeway bounds ordinary replay to 15m30s from issuance on synchronized clocks. Reauthenticate after expiration. Client logout only clears local memory. The original decision that password changes did not revoke prior tokens was superseded by ADR 0013: password reset atomically increments Auth's credential version, and every protected request checks that version against authoritative Auth PostgreSQL state after JWT verification. Tokens missing the claim or carrying a stale version require re-login. This adds a database availability and connection-pool dependency to protected requests; no cache or replica is used.

Identity remains authoritative for account lifecycle and active-account eligibility. Auth and Identity checks use separate queries and do not form one cross-module snapshot. Suspension prevents requests whose eligibility check observes the ineligible state, but cannot cancel requests already authorized. If an account is suspended and then reactivated while a still-current JWT remains unexpired, the JWT may become eligible again unless the credential version is also changed. Permanent invalidation of pre-suspension sessions or credentials is a required decision before operational account reactivation is enabled. Individual session revocation remains unavailable. Revisit session choice, revocation and UX before public use.

Use explicit Authorization bearer headers and browser memory only. Never persist tokens in URLs or web storage. Active XSS can still steal them. No ambient authentication cookies or cross-origin access are enabled. Cookies would require CSRF controls and a fresh review. Require TLS outside isolated development.

## Local controls and recovery

Registration, verification, login and recovery accept JSON up to 4096 bytes. Trim email, require printable ASCII and lowercase the whole address. Preserve password input up to 1024 bytes and require at least 15 characters at activation or reset. Argon2id v19 uses 64 MiB, three passes, one lane, independent 16-byte salts and 32-byte outputs. The process allows two simultaneous hashes. Unknown accounts use a dummy hash. Generic responses reduce disclosure but cannot guarantee equal timing. The in-memory limiter shares registration and login capacity. It allows bursts of 30 per peer IP and 10 per normalized email per registration or login route, refilling those amounts per minute. It caps entries at 4096 and fails closed when full. Restarts reset limits and replicas do not share them. Recovery uses the separate durable PostgreSQL admission policy in ADR 0013. Review abuse controls and availability before scaling.

Make generates missing local Auth secrets under ignored .secrets with owner-only permissions. Losing jwt_key invalidates previous tokens on recreation. Losing auth_app requires reprovisioning. Never reuse these secrets elsewhere. For planned rotation use a private Compose override to mount the previous 32-byte hex secret at /run/secrets/jwt_previous and set HEALTHOS_JWT_PREVIOUS_KID to its former ID (initially dev1). Replace jwt_key with a fresh 32-byte random hex secret, set HEALTHOS_JWT_KID to a unique ID and recreate the API. After 15m30s from last old issuance plus clock uncertainty remove the previous mount and ID and recreate again. On compromise stop affected issuers, remove the compromised key everywhere without overlap, investigate sanitized events, replace exposed material, restart and require login. Expiry alone cannot contain a compromised signer.

Public onboarding still requires reviewed real email delivery, production-ready password recovery and abuse controls. The isolated development recovery flow in ADR 0013 does not satisfy those gates. Security, production and promotion gates remain open.

Scale stateless API replicas first and budget total pool connections across replicas. Run migrations once per deployment. For extraction, measure workload and ownership needs, replace the consumer's in-process adapter, and plan data transfer, retry safety and failure handling. Add durable messaging only for a demonstrated requirement under [ADR 0009](0009-cost-conscious-infrastructure.md). No distributed runtime or production release is approved.
