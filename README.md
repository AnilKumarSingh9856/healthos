# HealthOS

Local development uses a Go API and PostgreSQL in Docker. The [development authentication API](contracts/openapi/auth.yaml) supports synthetic registration, login and current-account retrieval. The [Identity profile contract](contracts/openapi/identity.yaml) documents self-service personal display names. Read the [security limits and key procedures](docs/architecture/decisions/0012-modular-monolith.md) before using the local flows.

## Run locally

Use Docker Compose v2, Make, Bash, Python 3 and OpenSSL as a non-root user. Use synthetic data only.

```sh
make dev
curl http://127.0.0.1:18080/healthz
curl http://127.0.0.1:18080/readyz
make stop
```

`make dev` prepares local database secrets, provisions restricted roles, runs migrations and builds the API. Keep the ignored `.secrets/` files with their database volume. PostgreSQL has no published host port. The [health contract](contracts/openapi/health.yaml) covers GET and HEAD. Readiness checks the control, Auth and tenant pools.

## Local email-first registration

The development contract changed in migration 0014. Start the API with `make dev`. Use a unique synthetic address under `.test`.

```sh
curl --json '{"email":"sample@example.test"}' http://127.0.0.1:18080/api/v1/auth/register
```

The API accepts email only and returns a generic 202. When eligible, the local adapter writes a private message to the ignored `.secrets/mailbox/` directory. No network email is sent. Open the matching message privately and follow its loopback link. The form removes the fragment from the address bar. Choose a synthetic password of at least 15 characters and at most 1024 UTF-8 bytes. Only submitting the form creates the account. Log in separately using the [API contract](contracts/openapi/auth.yaml).

Keep this directory private and discard test messages after use. It contains live bearer secrets until verification or expiry. Never paste them into reports or shell commands. The default link targets the standard Compose loopback port 18080. Repeating registration requests another link subject to cooldown and quota. Existing links remain valid until expiry or successful activation.

Existing synthetic credentials have no verification timestamp and are disabled for login and current-account access. Their addresses remain reserved. For development use a new synthetic address. Migration 0015 assigns existing credentials credential version 1 without changing their hashes, verification timestamps or account status. JWTs carry that version, and every protected request checks it against Auth PostgreSQL state as well as current Identity eligibility. Tokens without the claim or with an old version require re-login.

## Local password recovery

Forgot/reset password is available only in the isolated development API. Submit a synthetic address to `POST /api/v1/auth/forgot-password`; valid requests receive a generic response. Eligible verified, active accounts receive a distinct message in `.secrets/mailbox/`. The recovery link uses a browser fragment; opening `/reset-password` does not change credentials. Choose a new synthetic password and submit the form. Log in separately afterward. Reset increments the Auth credential version, invalidates outstanding recovery links, and does not change verification or Identity lifecycle state.

Recovery tokens are random, single-use, stored only as SHA-256 digests, and expire after 30 minutes. Per-account reservations are limited to one per 60 seconds and five per rolling hour. Durable PostgreSQL peer-IP buckets also limit forgot/reset requests. At 4,096 active peers per endpoint, new peers receive 429 until space becomes available. A 202 audit outcome means accepted for processing. Look for aggregate `auth.recovery_operational_failures` counts each minute or at graceful shutdown. Only `RemoteAddr` is used; forwarding headers are not trusted. Do not put public proxies in front of this local endpoint or use real addresses, passwords, or patient data. This development control set is not a production abuse-prevention or healthcare security design.

The private mailbox directory is created owner-only by `scripts/dev-secrets.sh`; message files are owner-readable/writable. Messages contain live secrets. New filenames preserve the original PostgreSQL expiry even if you change either TTL or touch the file. Keep filenames intact. Legacy and damaged names are retained for manual review and secure disposal after expiry. Cleanup scans and sorts the directory and deletes at most 32 files per invocation. Run `make auth-maintenance` periodically to remove expired Auth challenges, stale IP buckets, and expired mailbox messages; each run is batch-limited. No external email is sent. Never paste message contents or recovery tokens into logs, reports, terminals or tickets.

## Personal Identity profile

The local development API exposes only the authenticated account's optional personal display name through `GET` and `PATCH /api/v1/me/profile`. Identity owns profile data and enforces active-account eligibility; Auth validates the bearer, credential version and account before handing a minimal internal user ID to Identity. The existing `/api/v1/me` response is unchanged.

PATCH requires both `display_name` (string or explicit `null`) and a positive `version`. The name is Unicode-trimmed and NFC-normalized, permits multilingual scripts, and is limited to 100 code points and 400 UTF-8 bytes. Control characters and unsafe directional formatting controls are rejected. A successful change increments the independent profile version. Identical current values preserve the version and timestamp; stale versions return 409 `conflict`. Read the [Identity profile contract](contracts/openapi/identity.yaml) and [ADR 0014](docs/architecture/decisions/0014-universal-identity-profile-and-authenticated-actor.md) for precise behavior and limitations. Profile values are personal data; they are not legal names or authorization attributes.

## Existing development databases

Back up the database and stop old application processes before upgrading. Control migration 0011 replaces retired versions 0002 through 0010 for fresh installations. On upgrade it archives the prior control schema in `legacy_control`, revokes application access and copies IDs, status and timestamps into `healthos.users`. Only users from version 0004 need public IDs assigned. Migration 0012 moves the table to `identity.users` and preserves reads and inserts through a `healthos.users` view. Archived data stays on disk. Migration 0013 adds Auth credentials without backfilling accounts. Migration 0017 adds optional profile fields and replaces broad `control_app` table permissions with reviewed column-level grants while preserving the compatibility view. Keep the generated auth_app and jwt_key files private alongside the original database secrets.

## Verification

Run `make check` and `make lint` with Go 1.27.5. Run `make db-verify` for migration, privilege, user constraint and tenant isolation checks. For live HTTP checks, install `scripts/health-requirements.txt` in a virtual environment and run `make foundation-verify` and `make health-verify` with the development API running. The OpenAPI probe in the Auth fixture validates both the Auth and Identity contracts and exercises profile access with two synthetic users.

Run both isolated integration suites with the same Python environment and Docker available. They use random loopback ports and remove their disposable projects on exit. The Python Auth probe injects permission failures and must run only through this wrapper. The wrapper vets the `authfixture` and `identityfixture` Go tests and runs each tagged PostgreSQL fixture three times inside the disposable database container on both fresh and populated schemas. It requires the pinned Go toolchain on the host. Never run fixture probes against an existing database.

```sh
uv run --with-requirements scripts/health-requirements.txt -- bash scripts/auth-verify.sh fresh
uv run --with-requirements scripts/health-requirements.txt -- bash scripts/auth-verify.sh populated
```

See [ADR 0013](docs/architecture/decisions/0013-auth-password-recovery-and-credential-revocation.md), [ADR 0014](docs/architecture/decisions/0014-universal-identity-profile-and-authenticated-actor.md), [backend conventions](docs/architecture/backend-structure.md) and [contributing](CONTRIBUTING.md). Development recovery and profile functionality do not claim production readiness; production, healthcare security, availability, recovery, account-revocation, staging-promotion and release gates remain open.
