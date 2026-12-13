# Local PostgreSQL runbook
Prerequisites: working Docker Engine + Compose, bash, openssl, Python 3 and make; no native PostgreSQL install. Use a fresh dedicated HealthOS Compose project with synthetic data only. Never share this project's admin secrets.

1. From the repository root run `make db-secrets` (creates ignored .secrets files on first use, preserves existing files).
2. Run `docker compose config -q`, then `make db-verify`. This starts PostgreSQL, provisions databases/roles, applies both baseline migrations, and verifies legitimate app login, limited privileges and denied cross-plane access. Read failures before retrying. A PostgreSQL health probe only tests server acceptance; actual login is checked by verification.
3. Re-run `make db-verify` to exercise re-application. Then `docker compose restart postgres` and `make db-check-existing` to check existing migration records and grants without reapplying provisioning or migrations. This demonstrates baseline metadata persistence, not recovery of actual application data. Inspect `docker compose ps` and `docker compose logs postgres` privately; do not share credentials or sensitive logs.
4. `make dev` starts the native Go API after DB bootstrap. Check `/healthz` and `/readyz`; readiness depends on both local database planes.
5. `make stop` stops services without deleting data. Do not run down -v, prune, or remove volumes without explicit approval. Existing volume with missing secrets: restore original secret files; do not regenerate. If bootstrap is partially applied, inspect the existing roles/databases, correct failures, and rerun; no destructive repair.

Expected DB verifier output: "Database connectivity, restricted roles and cross-plane access checks passed." It must return nonzero on any failure. Verification note (2026-12-13): `make db-verify` and `make db-check-existing` passed after PostgreSQL restart, including role/plane checks, migration checksum verification, synthetic RLS and rollback checks. This does not prove backup restore, schema rollback or complete product tenant isolation.

Record exact image digests from docker image inspect after pull, commands, timestamps and results. The source tags are pinned, not digests. Local Compose secrets are host files, and Docker access is privileged; secure the host. Production secrets, TLS, backups, HA and isolation require separate review.
