# CORE-01 remaining authentication increment

Phone enhancements and delivery are deferred at the owner's request. Preserve the tested phone code and existing migration history. Baseline f82492f passed Actions 49510443674.

## Credential management
- GET /api/v1/auth/recover starts fresh hosted authentication (prompt=login); the user selects the provider's recovery option. It is not a HealthOS password-reset endpoint.
- GET /api/v1/me/security-settings redirects an authenticated caller to the configured provider's self-service page. Passwords, TOTP enrollment, passkeys and supported recovery methods remain provider-owned.
- Synthetic return-code password recovery and current-password change, invalid/replayed proofs, and test-only TOTP enrollment/authentication are exercised in the existing required verification script. No actual mail, OTP, password or authenticator secret is logged or handled by HealthOS runtime. The test-only authenticator is not production cryptography.
- New development defaults enable unknown-username masking and a 10-attempt password lockout. Existing instance policy must be checked separately. UI enumeration behavior, mail delivery, passkey/WebAuthn browser acceptance, recovery-code flows and provider-session revocation propagation remain open.

## Application protections
- Entry limiter: 60 requests per peer / 600 total per minute, fixed window, bounded per-process memory, actual transport peer only. No trust of forwarded headers. This is a local safety limit, not distributed brute-force protection. Production proxy and rate policy require review.
- Migration 0009 records transactional session creation/revocation, account status changes and identity revocation in an append-only-to-runtime history table. No actor is fabricated, no raw credentials or contact values. Full audit actors, denied attempts, security event publication, read access, retention and TRUST-02 integration are outstanding.
- Explicit development maintenance command make identity-cleanup deletes at most 500 sessions inactive for over 30 days. Database function restricts retention and runtime cannot delete sessions directly. Security history survives cleanup. This is an initial development policy chosen for this increment, not a production retention decision. No automatic schedule or existing local data deletion is performed by this change.
- Explicit external identity linking needs proof of both identities and an approved provider configuration; never link on email. Provider-wide logout and password-reset propagation need a verified signed notification or provider-session validation contract. Local logout-all remains separate and must not be represented as global SSO revocation.
- CI and remaining product acceptance are required. No promotion or CORE-02 start.

## Provider back-channel logout adapter
Migration 0010 binds newly issued application sessions to a digest of verified issuer, subject and sid. A durable tombstone is serialized with issuance to prevent reissue after logout. The callback verifies ZITADEL signature, issuer, exact audience, expiry, iat, jti, event and nonce absence using the existing OIDC verifier, then invalidates only the corresponding provider session. Legacy sessions without sid are not retroactively assigned a binding. No token or raw sid is stored. Provider registration and actual asynchronous delivery remain separate acceptance; no claim of global provider logout or password-reset session propagation. Marker retention must be reviewed before production. See pinned upstream v4.21.0 apps/docs/content/guides/integrate/back-channel-logout.mdx.
