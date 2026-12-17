# CORE-01 Universal Identity — development design

**Status:** Development implementation authorized on 2026-12-13. Production use and release are not approved. This public design contains no private product requirements.

## Scope and decisions

Build 01 gives each person an immutable internal HealthOS UUID (UUIDv7 for new accounts, UUIDv4 for existing ones) and immutable public `usr-` identifier, links that person to one or more explicitly authorized external identities using exact trusted `(issuer, subject)` pairs, stores profile and contact data with provenance, and manages identity-bound opaque server-side application sessions. ZITADEL owns credentials, authentication, MFA, passkeys, recovery and identity-provider sessions. The module does not own tenants, memberships, clinical records, credentials, administrative access or patient chart matching. See [ADR 0011](decisions/0011-identifiers.md) for the project-wide identifier policy.

Email and phone are contact data only and are neither globally unique nor used to link accounts. Email normalization preserves local-part case and normalizes only the domain; phone normalization accepts explicit international numbers and stores E.164 form. New identity mapping creation happens only after successful OIDC verification. Pending, suspended, closed accounts and revoked identities cannot start or retain authenticated application sessions. Existing issuer/subject mappings must resolve to the same internal UUID; revoked mappings cannot be reused or reactivated. Profile updates may include the returned version to reject stale writes; omission is temporarily retained for old clients.

## OIDC and session flow

1. `GET /api/v1/auth/login` validates an optional same-origin local return path, creates unpredictable single-use `state`, `nonce` and PKCE verifier values, stores them in a short-lived HttpOnly SameSite=Lax transaction cookie, and redirects to the configured ZITADEL authorization endpoint.
2. `GET /api/v1/auth/callback` requires and consumes the transaction cookie, compares state in constant time, exchanges the code with the PKCE verifier, and verifies signature, exact issuer, configured audience/client ID, expiry and nonce with maintained OIDC/OAuth libraries. It checks `email_verified` before storing an email address. It does not accept roles or tenant claims as authorization.
3. The verified issuer/subject is resolved or created transactionally; the account and mapping must be active. A new user receives an internal UUIDv7 and a 16-character public identifier suffix from the approved Crockford alphabet. A verified email is recorded as a contact with identity provenance. The token is discarded after the callback. Only a random opaque session token is returned in a Secure, HttpOnly, SameSite cookie; its SHA-256 digest and identity mapping are stored server-side. Raw ID/access/refresh tokens are never persisted or logged.
4. Authenticated handlers load the session from PostgreSQL, enforce expiry/revocation/account status, and put the internal UUID in a typed request context. Cookie-authenticated state changes require same-origin `Origin` checking. Responses are `no-store`.
5. Logout revokes the current application session. Session listing exposes only non-secret metadata. Revocation requires ownership; revoking another user's session returns the same not-found behavior as an unknown session. ZITADEL browser SSO logout is not treated as application-session revocation and is not promised by this increment.

## Data and transaction design

Control-plane schema `healthos` contains `users`, `user_identities`, `user_profiles`, `user_contacts`, and `application_sessions` plus login transactions. `users.id` remains the immutable UUID primary key supporting versions 4 and 7 and `users.public_id` is unique, canonical, and immutable. Identity uniqueness is on `(issuer, subject)`; composite keys ensure session and verification-provenance mappings belong to the same user. Email values are not globally unique. Sessions store a SHA-256 digest of a separate 256-bit random bearer value, identity ID, and a PostgreSQL INET address; raw tokens are never stored. Runtime grants are limited to required tables/columns. Migrations 0005 and 0006 are additive and retain legacy profile/identity email columns until a reviewed contract migration.

Mapping and profile bootstrap occur in one database transaction after token verification. Session creation and login timestamps are transactional. Single-session revocation is atomic; all-session revocation serializes with session creation via the account lock. PostgreSQL unique violations resolve concurrent first-login races by loading the winning mapping; a different mapping is never attached to the same user implicitly.

## API contract

- `GET /api/v1/auth/login` — begin Authorization Code + PKCE; 302 to exact configured issuer.
- `GET /api/v1/auth/callback` — complete code exchange; 303 to validated local path.
- `POST /api/v1/auth/logout` — revoke current session and expire cookie; 204.
- `POST /api/v1/auth/logout-all` — revoke all existing application sessions of the authenticated user under the account lock; 204. This does not revoke upstream provider sessions.
- `GET /api/v1/me` — return compatibility UUID `id`, canonical `public_id`, account status/version and own profile.
- `PATCH /api/v1/me` — validate and update allowlisted personal profile fields; nullable names distinguish omission from clearing; no email/contact verification or account-status mutation.
- `GET /api/v1/me/sessions` — list the caller's active sessions without credential material.
- `DELETE /api/v1/me/sessions/{sessionID}` — revoke only a caller-owned session; `DELETE` of the current session also clears its cookie.

Unauthenticated requests receive 401. Invalid callback transactions receive a generic 400/401 without provider details. OIDC and database errors do not reveal account existence. All API examples use synthetic values.

## Implementation boundaries

Domain and application packages use standard Go types and narrow repository/verifier/session ports. PostgreSQL uses pgx; HTTP uses net/http and Chi; request payloads use Validator v10. Zerolog receives no codes, tokens, cookies, email or provider error payloads. OIDC discovery and verifier use `coreos/go-oidc`; code exchange and PKCE use `golang.org/x/oauth2`. No new runtime service or paid provider is introduced.

## Verification and open conditions

Tests cover UUIDv4 compatibility, UUIDv7 creation, public ID invariants, normalization, contact provenance, lifecycle transitions, profile validation and concurrency, malformed/expired/replayed OIDC transactions, invalid tokens, CSRF/origin failures, identity/session revocation, ownership and concurrent first login. The control database was observed to contain two synthetic user mappings under reserved `.invalid` issuers. Migration 0005 preserves their internal UUIDs, public IDs are generated in the migration, and any ambiguous sessions are revoked rather than attributed by email. Live PostgreSQL integration passed using the restricted app and cleanup roles. Live ZITADEL authentication checks passed at c8e50f3 in CI; see the correction engineering note. Subsequent changes require new evidence.

The private requirements have been reviewed in the project context without publishing them. Product acceptance gaps remain documented in the correction engineering note; the API retains generic authentication denials and existing field names pending any reviewed contract changes. The reusable principal conveys only validated account, mapping and session identifiers, not role or tenant authorization. Local development evidence does not establish production security, availability, recovery, privacy, regulatory readiness or release approval.
