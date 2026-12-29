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
