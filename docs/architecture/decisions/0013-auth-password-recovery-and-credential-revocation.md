# ADR 0013 · Auth password recovery and credential revocation

Approved with conditions for isolated development. Credential-version revocation was implemented in Phase 1. Password recovery is now implemented for the isolated synthetic development API; this does not claim that HealthOS is production-ready.

## Context

Auth owns credentials and Identity owns account lifecycle and eligibility. The development API uses PostgreSQL, Argon2id and short-lived HS256 bearer JWTs. Password recovery must not activate, verify, unsuspend or reopen an account. Previously issued access tokens need a defined password-change revocation policy.

## Approved credential-version design

Auth owns `auth.credentials.credential_version`, a PostgreSQL `BIGINT NOT NULL DEFAULT 1` with a positive-value check. Existing credential rows receive version 1 without changing password hashes, verification timestamps or Identity status. Auth can read it; the recovery migration grants update only on `password_hash` and `credential_version`, for the atomic reset operation. Auth cannot update email or verification state.

Login reads the password hash and version from one credential row in one query. It verifies that hash and issues a JWT containing a positive integer `credential_version`. A credential change must replace the hash and increment this value atomically. No login or automatic session follows a reset.

Every protected request validates JWT signature and standard claims before database access, then checks that the Auth credential exists, is verified and has the claimed version. It then asks Identity to confirm that the account is active. Missing, malformed, non-positive or stale versions, missing credentials and ineligible accounts use the existing unauthenticated response. Dependency failures fail closed through existing error mappings. Tokens without the new claim are rejected; re-login is required. `/me` reuses the Auth and Identity results obtained during authentication.

This design deliberately adds an authoritative Auth database lookup to protected requests. It uses no cache, replica, session table, blacklist, Redis or new dependency. Auth does not read or write Identity lifecycle state. Separate Auth and Identity queries cannot make credential and account-state checks one atomic cross-module snapshot; an in-flight request can race with a lifecycle change. Recheck this limitation before authorizing clinical or financial operations.

### Revocation alternatives

| Option | Benefits | Costs and limitations |
| --- | --- | --- |
| Let short-lived JWTs expire | Stateless verification; no extra per-request query | A token remains usable for its remaining lifetime after a password change. The existing 15-minute lifetime plus 30-second leeway bounds ordinary replay only when clocks and validation are healthy. |
| Auth credential version, selected | Invalidates all older Auth-issued credentials after a database change; one small authoritative lookup per protected request; remains within existing PostgreSQL and Auth ownership | Adds database availability and connection-pool dependency to every protected request. Does not cancel a request already authorized or atomically order checks with Identity lifecycle. |
| Credential-change timestamp | Can invalidate tokens issued before a timestamp | Depends on timestamp precision, clock semantics, and reliable atomic updates; does not improve the per-request database dependency and is less explicit than a monotonic integer. |
| Server-side sessions or revocation records | Can revoke an individual session or token and support session inventory | More state, write/read paths, retention and operational burden. A session table or Redis is not justified for the current local development scope. |

Version validation is approved for development; production suitability requires workload measurements, availability and recovery review, access-control consistency analysis, and owner approval. Do not claim a performance improvement. Pool capacity is configured per process; measure query latency, connection occupancy, saturation and database-outage behavior before scaling or production use.

## Recovery design implemented for isolated development

Use a dedicated Auth-owned `auth.password_recovery_challenges` table. Do not reuse `auth.email_registrations` or introduce a generic token framework. A dedicated table gives password recovery explicit purpose isolation, lifecycle, constraints and grants.

| Alternative | Advantages | Disadvantages / decision |
| --- | --- | --- |
| Dedicated recovery challenge table (selected) | Strong database-level purpose separation; independent retention and narrow update grants; recovery cannot consume registration rows | Adds one small Auth-owned table, indexes and cleanup path. |
| Add a purpose column and reuse email-registration storage | Fewer tables and potentially shared low-level query code | Couples distinct lifecycles and grants; every query and mutation must enforce purpose; a predicate omission can verify or recover across purposes. Not selected because security isolation is more valuable than avoiding one table. |
| Generic emailed-token framework | Could centralize future token purposes | Adds abstraction and flexible semantics without current consumers; obscures purpose-specific retention, constraints and transaction rules. Not selected. |

The implemented shape is:

```sql
CREATE TABLE auth.password_recovery_challenges (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth.credentials(user_id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    consumed_at timestamptz,
    CHECK (consumed_at IS NULL OR consumed_at >= created_at)
);
CREATE INDEX password_recovery_challenges_recent
    ON auth.password_recovery_challenges(user_id, created_at DESC);
CREATE INDEX password_recovery_challenges_cleanup
    ON auth.password_recovery_challenges(created_at, expires_at, consumed_at);
```

The migration also creates `auth.password_recovery_ip_buckets`, keyed by endpoint and PostgreSQL `inet` peer address, with a constrained token count and timestamps. Its rows are capped at 4096 per endpoint by transactional admission; idle rows expire after five minutes. Challenge reservations use the `(user_id, created_at)` index for a 60-second cooldown and rolling-hour count. `auth_app` can read/insert challenges, update only `consumed_at`, and delete challenges for cleanup. It can access/update/delete the peer-IP bucket rows needed for durable admission and cleanup. It cannot change challenge digests, credential email/verification fields, or Identity data. The migration test proves permitted and denied columns using the restricted role.

The peer-IP token bucket allows bursts of 30 forgot requests and five reset requests, refilling one token every two seconds. It uses only the socket peer from `RemoteAddr`; forwarded headers are ignored. If the per-endpoint row cap is exhausted after stale-row pruning, new peer addresses fail closed with 429. `HEALTHOS_RECOVERY_TTL`, `HEALTHOS_RECOVERY_COOLDOWN` and `HEALTHOS_RECOVERY_PER_HOUR` configure the development account policy (defaults 30 minutes, 60 seconds and five; bounded by config validation). The IP policy is fixed in code for this development implementation. Neither configuration nor these limits are approved for production.

Generate 32-byte tokens with the standard-library cryptographic random source; send canonical unpadded base64url and persist only the SHA-256 digest. Use a 30-minute expiry, 60-second resend cooldown and at most five reservations per rolling hour, enforced durably in PostgreSQL. Reservations, including delivery failures, count. A per-user PostgreSQL transaction advisory lock serializes reservations and resets. Challenge purpose is isolated by its dedicated table; registration challenges are never queried or consumed by recovery.

Recovery messages remain synthetic-mailbox-only in isolated development. They are labeled separately from registration messages and contain a fragment URL; no application log includes the token. The dev secret setup creates the mailbox directory with owner-only permissions and message temp files use mode 0600. A delivery failure leaves the committed reservation counted and the API returns the same generic 202. Later retry is subject to cooldown and quota. `make auth-maintenance` performs bounded database batches (128 rows per table) and removes expired local messages and abandoned temporary files; invocation is explicit and no background worker is installed. Mailbox cleanup deletes at most 32 entries per run but scans the directory to find candidates; its scan cost therefore grows with mailbox contents and must be monitored/kept small in development.

A reset first performs a non-consuming digest lookup and Identity eligibility check, then hashes the new password under the existing Argon2id/process slot limits. In a single PostgreSQL transaction under the user advisory lock it revalidates the challenge, credential verification state and version, updates the password hash and increments the version with a compare-and-swap predicate, consumes the presented challenge and all unconsumed siblings. It does not update verification or Identity lifecycle data. A failed transaction leaves those database changes unapplied; after a lost connection during commit, outcome may be ambiguous and is not guaranteed rollback. Identity suspension can race after the precheck; subsequent authentication remains prohibited while the account is ineligible. A reset does not automatically log in.

### Maintenance and operational guarantees

Both reservation statements return the stored `expires_at`. A zero time without an error means suppression. The private mailbox names new files `<uuidv4>.<unix-microseconds>.<crc32>.txt` before publication by atomic rename. CRC32 over the first two fields detects accidental corruption only. The mailbox owner is trusted. Message bodies and fragment routes are unchanged. Cleanup uses the absolute expiry and local clock, independent of later configuration and file modification times. Keep application and database clocks synchronized. Legacy names and invalid metadata are skipped for manual disposal. Only abandoned numeric `.pending-` temp files use modification time, with a one-hour grace period. The deletion bound includes temp files. Reading and sorting all entries takes O(n) memory and O(n log n) comparison work, even when only 32 are removed. Cancellation is checked before and after listing and between entries. No database lookup per file is required.

The per-request audit records acceptance after peer admission. A process-local counter combines all returned operational errors, including Auth and Identity dependencies, generation, reservation, uncertain commits, delivery, cancellation and timeout. Unknown, ineligible and suppressed requests add nothing. The API loop logs only a nonzero aggregate once per minute and flushes on graceful exit. It omits request IDs, error text and stage labels because delivery-specific diagnostics could disclose eligibility. Low traffic can still permit inference. Abrupt shutdown can lose counts. The counter cannot confirm delivery or resolve an uncertain commit.

At PostgreSQL READ COMMITTED, an existing bucket uses a row lock and samples time after lock acquisition. First use takes the endpoint transaction advisory lock, rechecks the peer, prunes up to 32 stale unlocked rows, counts and inserts within that transaction. Cleanup skips locked rows. Concurrent maintenance may leave an admission denied until retry. Active clients retain their balances at capacity. Legitimate new peers can be denied while the endpoint stays full. This remains a production availability gate. No forwarding header or in-memory fallback overrides the durable policy.

The per-user transaction lock orders recovery reservations and resets across connections. A reservation committed before a successful reset is consumed even if delivery finishes later. A reservation serialized afterward remains subject to the original cooldown and rolling quota, including consumed history. A login already holding a credential snapshot may issue an old-version token after reset. Subsequent authoritative validation rejects it. Requests already authorized can finish.

## Recovery security invariants

- Forgot-password returns the same 202 success envelope for unknown, unverified, suspended, closed, suppressed, and service-side dependency/delivery outcomes after peer-IP admission. Malformed input and IP admission/rate-limit failures are handled before account lookup and are allowed to return 400/413/429/503. Timing equivalence is not guaranteed; verified eligible addresses take more database work and may write a message. The owner deferred a PostgreSQL-backed asynchronous outbox proposal; this synchronous endpoint is development-only and must not be exposed for production recovery until timing and abuse controls are reviewed. Per-request audit data contains no email, token, or service outcome for the account-dependent portion.
- Recovery tokens are unpredictable, purpose-specific, stored only as digests, expiring and single-use. GET must only render a safe confirmation page; it must not consume a challenge or change credentials.
- Invalid, expired, used and superseded challenges receive the same safe response.
- A reset changes only Auth credentials and challenges. It never changes verification or Identity lifecycle state. Suspended and closed accounts cannot authenticate after recovery.
- Do not automatically log in after reset. Require ordinary login with the new password.
- Bound database reservation and mailbox growth with documented maintenance and explicit limits. Durable account and peer-IP request limits work across process restarts and replicas. Challenge rows are cleaned in bounded batches after they are older than one hour and consumed or expired. IP rows have a fixed 4096-per-endpoint cap and short inactivity retention. Cleanup is explicit; backlog can grow if maintenance does not run as often as reservations arrive. The synthetic mailbox has a per-run deletion bound but no hard file-count cap; it is for isolated development only.
- Argon2id remains subject to existing validated password limits and process concurrency controls. Do not increase memory or CPU settings without measured capacity review.
- Never expose secrets in application logs. Avoid query-string tokens; use a browser fragment or another reviewed delivery pattern, no third-party assets, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, and clear the secret from browser-visible state promptly.
- Review trusted-proxy configuration before using forwarded client IPs. Never trust arbitrary forwarding headers. Durable email/account limits are required; any persistent IP quota requires an explicit design and privacy/retention review.

The development design accepts a documented race in which suspension can occur between an eligibility check and an already-authorized in-flight recovery operation. This is acceptable only for isolated development where subsequent authentication remains prohibited while the account is ineligible. It is not approval for production healthcare workflows.

## Implemented API contracts

`POST /api/v1/auth/forgot-password` accepts the strict JSON envelope with one required `email` string: trimmed printable ASCII, normalized case-insensitively, maximum 254 characters, no unknown or duplicate properties. After durable peer-IP admission, valid requests receive the same generic 202 success envelope whether or not a recoverable account exists, including account-dependent database and delivery failures. Pre-lookup syntax, payload, rate-limit and IP-bucket dependency failures use the existing 400, 413, 429, 503 or 504 envelopes.

`POST /api/v1/auth/reset-password` accepts `token` and `password`, both required, with no unknown or duplicate properties. Token is a canonical URL-safe 43-character encoding of 32 random bytes. Password is at least 15 Unicode code points and at most 1024 UTF-8 bytes, using existing password hashing. Success returns a generic 200 success envelope and requires a separate login. Invalid, expired, consumed, superseded, unverified, suspended, closed or missing-account recovery requests use stable `invalid_recovery`; malformed password/request input remains `invalid_request`.

`GET /reset-password` serves a static confirmation form. It keeps the secret in the fragment, removes the fragment from browser history, has no external assets, and submits the secret only by POST after explicit form submission. It sends `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, and a nonce-based restrictive CSP. GET does not consume a challenge or alter credentials. Existing registration, email verification, login and `/me` request/response contracts are preserved; the new endpoints and `invalid_recovery` code are additive.

## Delivery phases and gates

1. **Credential revocation foundation (implemented):** additive Auth migration; version read access; consistent login credential snapshot; strict version claim; authoritative validation on protected requests; tests and documentation. Existing claimless JWTs require login again.
2. **Recovery implementation (implemented for isolated development):** dedicated challenge schema, constrained column grants, durable per-account and per-peer-IP limits, additive API contracts, safe confirmation page, atomic password/version/challenge transaction, synthetic delivery and explicit cleanup.
3. **Production-readiness (not approved or claimed):** real email ownership and delivery, abuse and trusted-proxy policy, production secrets and key management, availability and disaster recovery, audit/monitoring, privacy/legal review, threat modeling, measured database capacity, clinical/financial authorization consistency, release and staging gates. Current rate limits and mailbox behavior are development controls, not proof of production readiness.

Development implementation does not satisfy or waive production, security, recovery, staging-promotion or release gates. No commit, push, merge or promotion is implied.
