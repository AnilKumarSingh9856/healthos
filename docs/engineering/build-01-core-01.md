# Build 01 — CORE-01 Universal Identity

**Evidence note:** This page records the earlier Keycloak implementation snapshot from 2026-12-13. It is retained as history; its Keycloak-specific configuration and test results do not verify the current ZITADEL cutover or ADR 0011 migration.

**Status:** Development implementation in progress. Owner authorized the listed scope on 2026-12-13. Build 00 production-readiness/release gates remain open.

## Design and scope

At the time of this snapshot, the implementation used immutable internal UUIDs and unique trusted issuer/subject mapping, kept verified email as a profile attribute, delegated authentication to Keycloak, and stored digested opaque application session identifiers. The current decision replaces Keycloak with ZITADEL and adds public user IDs, expanded profile/contact models, and identity-bound sessions; see the current design and ADRs 0010/0011.

## Implementation inventory

See the working tree changes for models, use cases, pgx adapter, control migration, OIDC adapter, Chi handlers, routes, OpenAPI and tests. The local Keycloak public PKCE client uses exact loopback development redirects. The API OIDC configuration is disabled unless all three OIDC environment values are set.

CORE-01 also includes shared typed application errors, HTTP response/status/validation/pagination helpers, request correlation, PostgreSQL/Keycloak error translation, and the documented success/error envelopes. These are implemented alongside this module's API boundary, not as a separate infrastructure phase.

## Implemented tables and APIs

The control-plane migration creates `healthos.users`, `healthos.user_identities`, `healthos.user_profiles`, `healthos.application_sessions` and `healthos.oidc_login_transactions`. Identity is unique by the exact trusted issuer/subject pair; sessions store only opaque-token digests. The API runtime uses the restricted `control_app` role; the integration test runner uses `control_migrator` only for isolated fixture mutation and cleanup.

The working development APIs are:

- `GET /api/v1/auth/login` and `GET /api/v1/auth/callback` for Keycloak Authorization Code + PKCE.
- `POST /api/v1/auth/logout` to revoke the current session.
- `GET`, `HEAD` and `PATCH /api/v1/me` for the caller's own account/profile.
- `GET` and `HEAD /api/v1/me/sessions`, plus `DELETE /api/v1/me/sessions/{sessionID}` for caller-owned sessions.

The [OpenAPI contract](../../contracts/openapi/core-01-identity.yaml) documents the envelopes and stable error codes. Credential-free request examples are in [core-01-identity-examples.http](../../contracts/openapi/core-01-identity-examples.http).

## Verification results

Final development verification on 2026-12-13:

- `go mod tidy` and `go mod verify` — passed; all module checksums verified.
- `make check` — passed, including gofmt checks, `go vet ./...` and `go test -race ./...`. The dedicated synthetic PostgreSQL and Keycloak environment was configured, so the gated tests ran rather than skipped.
- `go build ./...` — passed.
- `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` — passed; no known vulnerabilities found.
- `make db-verify` — passed. It applied/verified migrations and checksums, checked restricted runtime roles and cross-plane denials, and completed synthetic RLS/rollback checks without deleting volumes.
- `make idp-verify` — passed; the existing realm's exact issuer and JWKS endpoint matched.
- `go test -race -count=1 -v ./tests/integration ./tests/security` — passed against the live development services. PostgreSQL coverage includes concurrent issuer/subject resolution and transaction rollback under `control_app`. Keycloak coverage includes successful PKCE login, callback replay rejection, missing transaction rejection, nonce mismatch rejection, exact issuer verification, wrong issuer/audience rejection, signature tampering, expiry, logout/revocation and protected-profile access.
- OpenAPI 3.1 validation with `openapi-spec-validator==0.7.2` — passed.
- Live API smoke checks — passed: readiness; 401/404/405 standard envelopes with request IDs; 401 HEAD with no body; and 200 HEAD `/healthz` with no body.

The test identity and its local credential file were removed after verification. No credentials or real user/patient data were committed.

## Open conditions and risks

- Reconcile behavior and lifecycle requirements against the approved private functional requirements before CORE-01 completion. Those requirements were not available in the repository or connected documents at implementation start and must remain private.
- These are development-only results. Local HTTP, provider routing and insecure development cookies are rejected for `production`; this is not evidence that production configuration is ready.
- Build 00 image, security, recovery, availability, privacy/regulatory and release evidence remains separate and open.
- Keep `staging` and `main` unchanged until their existing approval gates are satisfied.
