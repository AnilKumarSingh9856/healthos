# ADR 0013 · Auth password recovery and credential revocation

Approved with conditions for isolated development. This ADR records the approved design; it does not claim that recovery is implemented or that HealthOS is production-ready.

## Context

Auth owns credentials and Identity owns account lifecycle and eligibility. The development API uses PostgreSQL, Argon2id and short-lived HS256 bearer JWTs. Password recovery must not activate, verify, unsuspend or reopen an account. Previously issued access tokens need a defined password-change revocation policy.

## Approved credential-version design

Auth owns `auth.credentials.credential_version`, a PostgreSQL `BIGINT NOT NULL DEFAULT 1` with a positive-value check. Existing credential rows receive version 1 without changing password hashes, verification timestamps or Identity status. Auth may read the version; it receives no update grant until a reviewed password-reset implementation requires one.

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

## Approved recovery design for a later phase

Use a dedicated Auth-owned `auth.password_recovery_challenges` table. Do not reuse `auth.email_registrations` or introduce a generic token framework. A dedicated table gives password recovery explicit purpose isolation, lifecycle, constraints and grants.

The proposed shape is:

```sql
CREATE TABLE auth.password_recovery_challenges (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth.credentials(user_id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at)
);
CREATE INDEX password_recovery_challenges_recent
    ON auth.password_recovery_challenges(user_id, created_at DESC);
CREATE INDEX password_recovery_challenges_cleanup
    ON auth.password_recovery_challenges(expires_at, created_at);
```

Final migration review must verify query plans, delete semantics, Auth-only column grants and bounded cleanup. No password-hash or version update grant is authorized before that review.

Generate 32-byte tokens with the standard-library cryptographic random source; send a URL-safe encoding and persist only the SHA-256 digest. Use a 30-minute expiry, 60-second resend cooldown and at most five reservations per rolling hour, enforced durably in PostgreSQL. Reservations, including delivery failures, count. Concurrency control must serialize request and consume operations for one account without allowing registration challenges to cross purposes. The database is authoritative for time and limits. Implement bounded challenge and synthetic-mailbox maintenance explicitly; do not introduce a background service.

Recovery messages remain synthetic-mailbox-only in isolated development. They must be distinguishable from registration messages without logging the secret. Mailbox file permissions and retention must be checked. Delivery failure must not roll back a committed reservation or disclose account existence; later retry is subject to cooldown and quota. A reset consumes the presented challenge and invalidates outstanding sibling recovery challenges in the same transaction that changes the password hash and increments the credential version. A failed transaction must leave the password, version and challenges unchanged. An ambiguous database commit must be reported as uncertain, not as guaranteed rollback.

## Recovery security invariants

- Forgot-password responses do not disclose whether an address is registered, verified, suspended or closed. Bodies, status codes and observable dependency handling must not intentionally distinguish these cases. Timing equivalence is not guaranteed and must be measured.
- Recovery tokens are unpredictable, purpose-specific, stored only as digests, expiring and single-use. GET must only render a safe confirmation page; it must not consume a challenge or change credentials.
- Invalid, expired, used and superseded challenges receive the same safe response.
- A reset changes only Auth credentials and challenges. It never changes verification or Identity lifecycle state. Suspended and closed accounts cannot authenticate after recovery.
- Do not automatically log in after reset. Require ordinary login with the new password.
- Bound database reservation and mailbox growth with documented maintenance and explicit limits. Durable request limits must work across process restarts and replicas.
- Argon2id remains subject to existing validated password limits and process concurrency controls. Do not increase memory or CPU settings without measured capacity review.
- Never expose secrets in application logs. Avoid query-string tokens; use a browser fragment or another reviewed delivery pattern, no third-party assets, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, and clear the secret from browser-visible state promptly.
- Review trusted-proxy configuration before using forwarded client IPs. Never trust arbitrary forwarding headers. Durable email/account limits are required; any persistent IP quota requires an explicit design and privacy/retention review.

The development design accepts a documented race in which suspension can occur between an eligibility check and an already-authorized in-flight recovery operation. This is acceptable only for isolated development where subsequent authentication remains prohibited while the account is ineligible. It is not approval for production healthcare workflows.

## Proposed API contracts (not implemented)

`POST /api/v1/auth/forgot-password` accepts the existing strict JSON envelope with one required `email` string: trimmed printable ASCII, normalized case-insensitively, maximum 254 characters, no unknown or duplicate properties. Valid requests receive the same generic 202 success envelope whether or not a recoverable account exists. Request syntax/validation may return the existing 400, 413, 429, 503 or 504 envelopes, but dependency failures must not be shaped differently based on account lookup outcomes.

`POST /api/v1/auth/reset-password` accepts `token` and `password`, both required, with no unknown or duplicate properties. Token is a URL-safe 43-character encoding of 32 random bytes. Password is 15–1024 UTF-8 bytes, using existing password validation and hashing. Success returns a generic 200 success envelope and requires a separate login. Invalid, expired, consumed, superseded or ineligible recovery requests use one stable safe error code; final code selection must reuse existing shared errors where semantically correct or add a reviewed stable code before implementation.

No recovery confirmation page exists yet. If needed, a static page may receive a fragment and submit it only by POST. GET must have no credential or token-consumption side effect. Existing registration, email verification, login and `/me` request/response contracts are preserved.

## Delivery phases and gates

1. **Credential revocation foundation (approved Phase 1):** additive Auth migration; version read access only; consistent login credential snapshot; strict version claim; authoritative validation on protected requests; tests and documentation. No recovery table, endpoint, delivery, persistent rate limiting or cleanup work.
2. **Recovery implementation (separate approval):** dedicated challenge schema, reviewed write grants, durable account limits, POST contracts, safe confirmation UX, atomic password/version/challenge transaction, synthetic message behavior, bounded cleanup and full tests.
3. **Production-readiness (not approved by this ADR):** real email ownership and delivery, abuse and proxy policy, production secrets and key management, availability and disaster recovery, audit/monitoring, privacy/legal review, threat modeling, measured database capacity, clinical/financial authorization consistency, release and staging gates.

Development implementation does not satisfy or waive production, security, recovery, staging-promotion or release gates. No commit, push, merge or promotion is implied.
