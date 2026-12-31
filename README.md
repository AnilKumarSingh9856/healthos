# HealthOS

Local development uses a Go API and PostgreSQL in Docker. The [development authentication API](contracts/openapi/auth.yaml) supports synthetic registration, login and current-account retrieval. Read the [security limits and key procedures](docs/architecture/decisions/0012-modular-monolith.md) before using it.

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

Existing synthetic credentials have no verification timestamp and are disabled for login and current-account access. Their addresses remain reserved. For development use a new synthetic address. Migration 0015 assigns existing credentials credential version 1 without changing their hashes, verification timestamps or account status. JWTs carry that version, and every protected request checks it against Auth PostgreSQL state as well as the current Identity eligibility. Tokens without the claim or with an old version require re-login. No recovery or reactivation route is provided.

## Existing development databases

Back up the database and stop old application processes before upgrading. Control migration 0011 replaces retired versions 0002 through 0010 for fresh installations. On upgrade it archives the prior control schema in `legacy_control`, revokes application access and copies IDs, status and timestamps into `healthos.users`. Only users from version 0004 need public IDs assigned. Migration 0012 moves the table to `identity.users` and preserves reads and inserts through a `healthos.users` view. Archived data stays on disk. Migration 0013 adds Auth credentials without backfilling accounts. Keep the generated auth_app and jwt_key files private alongside the original database secrets.

## Verification

Run `make check` and `make lint` with Go 1.27.5. Run `make db-verify` for migration, privilege, user constraint and tenant isolation checks. For live HTTP checks, install `scripts/health-requirements.txt` in a virtual environment and run `make foundation-verify` and `make health-verify` with the development API running.

Run both isolated integration suites with the same Python environment and Docker available. They use random loopback ports and remove their disposable projects on exit. The Python Auth probe injects permission failures and must run only through this wrapper.

```sh
bash scripts/auth-verify.sh fresh
bash scripts/auth-verify.sh populated
```

See [backend conventions](docs/architecture/backend-structure.md) and [contributing](CONTRIBUTING.md). Production, security, recovery and release reviews remain open.
