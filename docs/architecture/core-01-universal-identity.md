# CORE-01 Universal Identity — development design

**Status:** Development implementation authorized on 2026-12-13. Production use and release are not approved. This public design contains no private product requirements.

## Scope and decisions

Build 01 gives each person an immutable HealthOS UUID, links that person to an external identity using the exact trusted `(issuer, subject)` pair, stores a minimal personal profile and account status, and manages opaque server-side application sessions. Keycloak owns authentication and credentials. The module does not own tenants, memberships, clinical records, credentials, administrative access or patient chart matching.

Email is profile/contact data only and is neither unique nor used to link accounts. New identity mapping creation happens only after successful OIDC verification. An inactive account cannot start or retain an authenticated application session. Existing issuer/subject mappings must resolve to the same internal UUID; collisions fail closed.

## OIDC and session flow

1. `GET /api/v1/auth/login` validates an optional same-origin local return path, creates unpredictable single-use `state`, `nonce` and PKCE verifier values, stores them in a short-lived HttpOnly SameSite=Lax transaction cookie, and redirects to the configured Keycloak authorization endpoint.
2. `GET /api/v1/auth/callback` requires and consumes the transaction cookie, compares state in constant time, exchanges the code with the PKCE verifier, and verifies signature, exact issuer, configured audience/client ID, expiry and nonce with maintained OIDC/OAuth libraries. It checks `email_verified` before storing an email address. It does not accept roles or tenant claims as authorization.
3. The verified issuer/subject is resolved or created transactionally; the account must be active. The token is discarded after the callback. Only a random opaque session identifier is returned in a Secure, HttpOnly, SameSite cookie; its verifier is stored server-side. Raw ID/access/refresh tokens are never persisted or logged.
4. Authenticated handlers load the session from PostgreSQL, enforce expiry/revocation/account status, and put the internal UUID in a typed request context. Cookie-authenticated state changes require same-origin `Origin` checking. Responses are `no-store`.
5. Logout revokes the current application session. Session listing exposes only non-secret metadata. Revocation requires ownership; revoking another user's session returns the same not-found behavior as an unknown session. Keycloak browser SSO logout is not treated as application-session revocation and is not promised by this increment.

## Data and transaction design

Control-plane schema `healthos` receives `users`, `user_identities`, `user_profiles`, and `application_sessions`. UUID primary keys are generated in Go with `google/uuid`; no email uniqueness constraint exists. Identity uniqueness is on `(issuer, subject)`. Sessions store a SHA-256 digest of a 256-bit random opaque bearer value, never the raw value. Each table has explicit timestamps/status checks, supporting indexes and foreign keys; app runtime grants are limited to the required tables and columns. Migrations are additive, advisory-locked by the existing migration runner and remain reversible by a forward recovery migration in production procedures.

Mapping and profile bootstrap occur in one database transaction after token verification. Session creation and session revocation are single-statement atomic changes. PostgreSQL unique violations resolve concurrent first-login races by loading the winning mapping; a different mapping is never attached to the same user implicitly.

## API contract

- `GET /api/v1/auth/login` — begin Authorization Code + PKCE; 302 to exact configured issuer.
- `GET /api/v1/auth/callback` — complete code exchange; 303 to validated local path.
- `POST /api/v1/auth/logout` — revoke current session and expire cookie; 204.
- `GET /api/v1/me` — return internal user ID, account status and minimal personal profile.
- `PATCH /api/v1/me` — validate and update only allowlisted personal profile fields; no email verification mutation.
- `GET /api/v1/me/sessions` — list the caller's active sessions without credential material.
- `DELETE /api/v1/me/sessions/{sessionID}` — revoke only a caller-owned session; `DELETE` of the current session also clears its cookie.

Unauthenticated requests receive 401. Invalid callback transactions receive a generic 400/401 without provider details. OIDC and database errors do not reveal account existence. All API examples use synthetic values.

## Implementation boundaries

Domain and application packages use standard Go types and narrow repository/verifier/session ports. PostgreSQL uses pgx; HTTP uses net/http and Chi; request payloads use Validator v10. Zerolog receives no codes, tokens, cookies, email or provider error payloads. OIDC discovery and verifier use `coreos/go-oidc`; code exchange and PKCE use `golang.org/x/oauth2`. No new runtime service or paid provider is introduced.

## Verification and open conditions

Tests cover UUID identity and mapping invariants, malformed/expired/replayed state, nonce mismatch, untrusted issuer/audience/signature/expiry, unverified email behavior, inactive accounts, CSRF/origin failures, session expiry/revocation/ownership, concurrent first login and migration constraints. The actual local Keycloak callback flow must run against a dedicated synthetic test client with exact redirects and public client PKCE; no test may seed real users or credentials.

The approved private functional requirements were not found in the repository or connected document sessions at implementation start. Reconcile endpoint semantics, profile fields, retention and lifecycle requirements against that private source before marking CORE-01 complete; keep the source out of Git. Local development evidence does not establish production security, availability, recovery, privacy, regulatory readiness or release approval.
