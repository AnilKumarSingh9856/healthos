# ADR 0014 · Minimal Identity profile and authenticated actor

Accepted for the isolated development product slice CORE-01A. The design is approved. Implementation is present in the local worktree; local verification is recorded by the delivery report. This decision does not authorize commit, push, promotion, or production use.

## Context and scope

An authenticated active user needs to retrieve, set, or clear one optional personal display name. The API also needs a minimal, reusable internal actor contract for protected modules. This slice does not include organization or tenant selection, professional relationships, clinical records, administrative account management, identity linking, MFA, or frontend work.

The approved local architecture is a single Go modular monolith with the existing Auth and Identity modules. Identity owns permanent user IDs, personal profile data, and account lifecycle. Auth owns passwords, verified authentication email, recovery challenges, credential versioning, JWT issuance, and authentication. PostgreSQL remains authoritative; the existing control and tenant database boundary is unchanged.

The initial requirements proposed retrieving display-name data through `/api/v1/me`. That projection is deliberately unchanged. Identity instead owns two additive endpoints:

- `GET /api/v1/me/profile`
- `PATCH /api/v1/me/profile`

The current Auth middleware validates the JWT and current credential version, verifies the credential, and checks active Identity eligibility before it adds an `actor.Actor{UserID}` to request context. Identity receives only that internal ID, then applies its own self-service and active-account policy. It does not import Auth internals or parse HTTP authentication. Auth's account projection remains private and `/api/v1/me` retains its existing response shape.

The original external-IdP-oriented requirements are not implemented or silently treated as satisfied. The approved local Auth flow provides the bounded outcomes needed here: authenticated caller identity, verified credential checks, an active-account check, and self-service profile operations. External IdP validation and linking, stronger session controls, MFA, and production identity assurance remain separate requirements.

## Identity storage and profile policy

Extend `identity.users` with nullable `display_name TEXT` and `profile_version BIGINT NOT NULL DEFAULT 1`. Existing rows keep IDs, public IDs, statuses, timestamps, credentials, and credential versions; display names start null and profile versions start at one. New users get the same defaults through PostgreSQL. Profile and credential versions are independent: a profile change does not revoke JWTs, and a password reset does not alter profile versions.

A separate `identity.user_profiles` table is deferred. This is one optional field with the same owner, lifecycle, access pattern, and transaction boundary as the user; a second table would add a join and lifecycle handling without an independent consumer. Reconsider separate profile storage if independent profile retention or access rules, substantially different growth/write patterns, or a separately owned profile lifecycle are demonstrated.

The name is optional and is not a verified legal name, identifier, login key, authorization attribute, or trusted HTML. The application accepts multilingual UTF-8, trims Unicode whitespace, normalizes to NFC using the already-pinned `golang.org/x/text`, preserves case and meaningful internal spaces, and enforces 1–100 Unicode code points and at most 400 UTF-8 bytes when non-null. It rejects invalid UTF-8, control characters, line separators, and the documented bidi override/isolate and directional formatting controls; ordinary script joiners remain allowed. JSON null clears the value. The strict PATCH decoder requires exactly `display_name` and `version`, distinguishes explicit null from omission, and rejects duplicate, case-variant, unknown, malformed, or trailing properties.

The database checks null-or-nonempty values, code-point and byte limits, positive versions, and ASCII `btrim` padding. PostgreSQL `btrim()` is not the full Unicode policy; application validation remains authoritative for Unicode whitespace, NFC, controls, and directionality. Column checks protect storage integrity but do not replace transport validation.

## Concurrency and transactions

`profile_version` is a positive `BIGINT`, separate from `credential_version`. PATCH requires the current version. Identity normalizes input before persistence and starts a short PostgreSQL transaction. It selects the user's profile and status `FOR UPDATE`, rejects missing/inactive users, compares the expected version before considering equality, and checks overflow before a real mutation. A changed value is updated with a status/version predicate, a null-safe difference predicate, one version increment, and an explicit `updated_at` change. A current-version no-op commits without an UPDATE and preserves both version and timestamp. A stale version conflicts even if its submitted name equals the stored name. Overflow on a real change fails safely; it never wraps.

The row lock serializes concurrent profile writes and serializes a write against a concurrent account status update. The mutation is authorized at the row-lock/update linearization point; it cannot change account status or credentials. A GET is a single non-locking profile/status read after Auth middleware's eligibility check, so a status transition can race with an already-authorized in-flight read. Auth and Identity remain separate owners and their lookups do not form one cross-module snapshot. An error before a confirmed commit rolls back the transaction; a lost connection while COMMIT is in flight can leave the outcome ambiguous and is not claimed to guarantee rollback. Clients should GET the current version after a conflict or uncertain result rather than blindly replay an old version.

No RLS or new database role is introduced. The trusted application actor boundary enforces self-only row access. `control_app` has only the required column grants, but a compromised `control_app` can still target other rows; column grants are not row authorization. Auth keeps its existing narrow registration insert and does not receive profile reads or updates. Tenant roles remain denied.

## Database permissions and compatibility

Migration 0017 revokes the existing broad `control_app` privileges on `identity.users` and restores SELECT only on `id`, `public_id`, `status`, `display_name`, `profile_version`, `created_at`, and `updated_at`; INSERT only on `id`, `public_id`, `status`, `created_at`, and `updated_at`; and UPDATE only on `display_name`, `profile_version`, and `updated_at`. User deletion, identifier/status/creation-time updates, profile-field insertion, Auth credential access, and DDL remain denied.

The `healthos.users` security-invoker view retains its original five-column shape and its supported reads/inserts. Profile fields are not exposed through it. Verification runs under the actual restricted roles because effective PostgreSQL grants are additive and table-level checks alone do not describe column grants. Migration 0017 is additive and does not rewrite earlier migration files. It alters the Identity table and validates named constraints; schedule it with the table-lock and validation work in mind, back up the control database, and verify both a fresh install and populated upgrade before promotion. There is no automatic destructive rollback; restoration must preserve the paired Auth/Identity control database.

## API, privacy, and limits

Both profile endpoints require the existing bearer authentication path and return the shared JSON envelope with `Cache-Control: no-store`. GET returns `{display_name, version}`, including an explicit null name. PATCH accepts only `{display_name, version}`; a real change returns the incremented version, a no-op returns the current version, stale input returns HTTP 409 `conflict`, and inactive/missing accounts use the existing 401 `unauthenticated` response. Existing `/api/v1/me`, registration, verification, login, recovery, JWT, and lifecycle contracts are not expanded.

Display names are personal data. Handlers emit only bounded operation/outcome audit fields and request correlation IDs; they never log request or response bodies or names. They do not render names as HTML. Responses are no-store. There is no client-supplied target identity, mass assignment, public lookup, or name-based authentication.

Protected profile GET adds one Identity profile SELECT after the existing Auth credential and Identity eligibility queries: three database statements per GET. A changed PATCH adds a profile `SELECT FOR UPDATE` and UPDATE after the same two authentication queries: four database statements. A valid no-op uses the locked profile SELECT but no profile UPDATE: three statements. Existing `/api/v1/me` remains two authoritative queries (Auth credential and Identity eligibility) and receives no profile-specific query. These are query counts from code paths, not performance measurements. No latency or capacity improvement is claimed; measure pool occupancy, latency, and database availability before production use.

The version is serialized as a JSON integer matching PostgreSQL BIGINT. JavaScript numbers cannot precisely represent all integers above `2^53-1`; clients should parse safely and the contract must be revisited before a profile version approaches that boundary. The current version is expected to remain small, but no implicit conversion or wraparound is allowed.

## Lifecycle and security limitations

Only active accounts may retrieve or modify a profile. Pending, suspended, closed, missing, and malformed actors are denied. Profile operations cannot reactivate accounts. Eligibility checks prevent subsequent protected requests while an account remains ineligible, but they do not cancel already-authorized requests.

There is a separate JWT lifecycle limitation: suspension followed by reactivation can make an unexpired, unchanged credential-version JWT eligible again. Permanent invalidation of pre-suspension sessions or credentials is a required architectural decision before operational account reactivation is enabled. This ADR does not add session storage, MFA, identity linking, account lifecycle endpoints, or cross-module transactions.

The API is a local synthetic-development slice. External identity proofing, production TLS and key custody, workload/capacity measurements, comprehensive account-state/session revocation, audit and monitoring policy, operational recovery, healthcare security review, staging promotion, and release gates remain outstanding. This implementation is not production readiness and does not close CORE-01.

## Verification state

The implementation adds domain/application/transport tests, a tagged real-PostgreSQL Identity fixture, fresh and populated migration coverage in the existing disposable Auth wrapper, restricted-role checks, OpenAPI validation, and two-user HTTP authorization tests. Results must be reported as locally executed, remotely verified, committed, or deployed separately; no remote CI result is implied by this ADR.
