# Build 01 — CORE-01 Universal Identity

**Status:** Development implementation in progress. Owner authorized the listed scope on 2026-12-13. Build 00 production-readiness/release gates remain open.

## Design and scope

The approved development baseline and assumptions are documented in [CORE-01 Universal Identity](../architecture/core-01-universal-identity.md). The implementation uses immutable internal UUIDs and unique trusted issuer/subject mapping, keeps verified email as a profile attribute, delegates authentication to Keycloak, and stores only digested opaque application session identifiers. It excludes tenant membership, clinical records, patient/professional profiles, credentials, custom authentication/cryptography and administrative APIs.

## Implementation inventory

See the working tree changes for models, use cases, pgx adapter, control migration, OIDC adapter, Chi handlers, routes, OpenAPI and tests. The local Keycloak public PKCE client uses exact loopback development redirects. The API OIDC configuration is disabled unless all three OIDC environment values are set.

CORE-01 also includes shared typed application errors, HTTP response/status/validation/pagination helpers, request correlation, PostgreSQL/Keycloak error translation, and the documented success/error envelopes. These are implemented alongside this module's API boundary, not as a separate infrastructure phase.

## Verification

Record only commands actually executed and their results here before declaring the slice complete. Required evidence includes Go race tests, migration apply/verify with runtime-role permission checks, concurrent PostgreSQL mapping/session checks, actual local Keycloak authorization-code + PKCE login, and negative callback/session cases.

## Open conditions and risks

- Reconcile behavior and lifecycle requirements against the approved private functional requirements before CORE-01 completion. Those requirements were not available in the repository or connected documents at implementation start and must remain private.
- A local Keycloak authorization-code flow and all migration checks are development verification, not production approval.
- Build 00 image, security, recovery, availability, privacy/regulatory and release evidence remains separate and open.
- Keep `staging` and `main` unchanged until their existing approval gates are satisfied.
