# Identity module

Identity owns permanent user IDs, account status and the optional personal profile. Auth owns authentication credentials and calls Identity through the narrow account-eligibility contract; Identity does not import Auth internals.

## Profile

The only self-service profile field in CORE-01A is nullable `display_name`, stored with an independent positive `profile_version` on `identity.users`. Identity exposes `GET` and `PATCH /api/v1/me/profile` through the existing authenticated Auth middleware. The actor is a validated internal user ID from `shared/actor`; request fields, query parameters, and headers cannot select another user.

Names are NFC-normalized and trimmed for Unicode whitespace. Non-null values must contain 1–100 code points and at most 400 UTF-8 bytes. Control characters, line separators, and unsafe directional formatting controls are rejected; legitimate multilingual scripts and internal whitespace are preserved. Null clears the name. Names are personal data, are never included in logs, and must not be used as verified legal identity or authorization data.

PATCH requires the current `version`. A real change atomically increments it and updates `updated_at`; a current-version no-op preserves both. Stale versions return 409 `conflict`, including when the proposed value equals the current value. The version is independent of Auth's credential version. The profile repository locks the Identity row during update, checks active status and expected version, and performs a conditional update in the same short transaction. Missing or inactive accounts receive the existing unauthenticated response.

`control_app` has only required column-level access. It can select the profile fields and update `display_name`, `profile_version`, and `updated_at`; it cannot change identifiers, status, or `created_at`, delete users, or access credentials. Auth retains its separate registration insert grant and has no profile read/update access. The security-invoker `healthos.users` compatibility view keeps its original five columns and does not expose profile data. These are column grants, not row-level security: self-only access is enforced by the trusted authenticated actor and application.

The protected profile paths make one additional Identity read for GET. A changed PATCH performs one locked profile read and one update. Auth's credential and Identity eligibility lookups still run first. Existing `/api/v1/me` remains unchanged and does not load profile fields. See [ADR 0014](../../../../../docs/architecture/decisions/0014-universal-identity-profile-and-authenticated-actor.md), the [OpenAPI contract](../../../../../contracts/openapi/identity.yaml), and the [verification guide](../../../../../README.md#verification).

This is an isolated synthetic-development feature, not production readiness. In-flight eligibility races, the known JWT revival risk after suspension/reactivation, production capacity, and operational account-revocation policy remain open.
