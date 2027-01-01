# Backend structure

## Go package conventions

The monorepo builds one API. See [ADR 0012](decisions/0012-modular-monolith.md) for ownership and deployment decisions.

```text
backend/go/
  cmd/api/                            process entry point
  internal/
    app/                              startup, wiring, healthcheck, shutdown
    modules/identity/
      identity.go                     account creation and eligibility contract
      internal/domain/                user and optional profile rules
      internal/application/           self-service profile use cases
      internal/adapters/http/         protected profile transport
      internal/adapters/postgres/     account and profile persistence
      migrations/                     Identity schema changes (0012, 0017)
    modules/auth/
      internal/application/           registration, login and current account
      internal/adapters/              HTTP, PostgreSQL, Argon2id and JWT
      migrations/                     control schema from version 0013
    platform/
      config/ database/ logging/ validation/
      httpserver/response/            transport and JSON contracts
    shared/audit/                     optional record metadata
    shared/apperror/                  stable errors
    shared/identifier/                UUIDs and public IDs
    shared/actor/                     minimal authenticated internal user ID
  migrations/control/                 bootstrap and immutable history
  migrations/tenant/                  bootstrap and isolation fixture
  tests/architecture/                 import rules
contracts/openapi/                     health and local authentication contracts
infrastructure/postgres/               provisioning, migration runner and checks
```

Go restricts imports of the [user model](../../backend/go/internal/modules/identity/internal/domain/user.go) to identity. Create module entry points and contracts when a use case needs them. Wire concrete dependencies through constructors. Interfaces belong to consumers. Keep public inputs and outputs independent of internal models. Pass request contexts through use cases and adapters.

Domain code owns invariants. Application code owns authorization, use cases and transactions. Keep Chi in HTTP adapters and pgx in storage adapters or pool setup. Keep shared packages independent of modules. Architecture tests inspect direct production imports. Review contracts, SQL access and transitive dependencies separately.

## Record audit fields

Choose fields per model from [shared/audit](../../backend/go/internal/shared/audit/audit.go). Embed `audit.Created` for creation time alone or `audit.Timestamps` for creation and last update. Identity users use only timestamps. Use `audit.Actors` for both actor IDs or declare a single optional ID directly. Actor IDs come from trusted application context.

For independent actions use named fields such as `Deleted *audit.Change` and `StatusChanged *audit.Change`. A nil field means no recorded action. A recorded action with nil By has no attributed user. Derive deletion from the presence of Deleted. Account closure remains an identity decision.

Pass one instant to the constructor. On later writes the owning use case supplies a UTC update time and persists changes atomically with the business fields. No automatic save hooks run. These fields describe current state and cannot reconstruct a full audit history.

## Migration from the previous layout

Paths below are relative to `backend/go`.

| Previous | Current |
| --- | --- |
| `cmd/api/main.go` | Entry point retained, startup and shutdown moved to `internal/app/app.go` |
| `internal/domains/identity/domain/model.go` and test | `internal/modules/identity/internal/domain/user.go` and test |
| `internal/platform/observability/logging/logger.go` and test | `internal/platform/logging/logger.go` and test |
| `internal/platform/config` and `validation` | Same paths, typed environment reads and explicit validator construction |
| `migrations/control/0011_users.up.sql` | Unchanged, followed by `internal/modules/identity/migrations/0012_identity_schema.up.sql` |

The runner merges historical control, Identity and Auth migrations by version using the same checksum ledger and advisory lock. Keep versions unique within the control database. Compose mounts all three directories read-only. Missing module files fail the job. Tenant migration discovery is unchanged. Identity migration 0017 adds optional display-name and profile-version fields and replaces broad `control_app` table permissions with reviewed column-level grants; the `healthos.users` security-invoker view retains its original five columns.

## Verification for Go changes

Run `make check`, `make lint` and `make db-verify` at the root. Run `go mod verify`, `go build ./...` and `go test ./...` from the Go module. Verify live health responses with and without database connectivity. Exercise fresh installation, populated upgrade, replay, permissions and rollback. Report unexecuted checks.


## Authentication verification

Run both disposable suites in the [local guide](../../README.md#verification). The populated fixture starts at 0012 with synthetic UUIDv4 users, adds a UUIDv7 user plus unverified and verified legacy credentials before the later Identity profile migration, and checks preservation of account status/timestamps and version-1 defaults. Both fixtures check migration replay, duplicate version rejection, global ordering, grants, version constraints and stale-token denial, profile defaults and constraints, column grants and compatibility-view shape, concurrent registration/verification/recovery/profile updates, resend and replay behavior, recovery enumeration masking, cross-purpose token rejection, challenge constraints and single-use sibling invalidation, durable IP limits across API recreation, local delivery failure, bounded maintenance, mounted key rotation, denial after status changes, disconnect and permission-loss rollback, response schemas, protected-request fail-closed behavior and health with PostgreSQL stopped. Profile GET/PATCH use the validated Auth actor; `/api/v1/me` remains unchanged and does not retrieve profile fields.

The wrapper vets and compiles the `authfixture` and `identityfixture` Go tests, then runs each fixture three times through the disposable server's Unix socket after the live HTTP checks. Admin connections seed synthetic rows, hold locks, observe waits, inject failures and terminate a blocked fixture connection before commit. Adapter operations run under the application roles. Test barriers exercise reservation/reset ordering, profile compare-and-swap and suspension ordering, login paused after its credential read, maintenance during sibling consumption, and contention at the IP cap. A missing fixture marker fails each suite. A pre-commit disconnect proves rollback only for that case. No deterministic lost-COMMIT-acknowledgment simulation is included.

For a local hash benchmark after building the development image and preparing its secrets, compile the test binary for the same Linux architecture and mount it into the API service. Run from the repository root on Linux.

```sh
bench=$(mktemp -d)
(cd backend/go && CGO_ENABLED=0 go test -c -o "$bench/password.test" ./internal/modules/auth/internal/adapters/password)
HEALTHOS_UID=$(id -u) HEALTHOS_GID=$(id -g) docker compose run --rm --no-deps \
  --entrypoint /password.test -v "$bench/password.test:/password.test:ro" api \
  -test.bench=. -test.benchtime=10x -test.count=3
```

On a Core i5-1240P, linux/amd64, Go 1.27.5, the 256 MiB development container measured 114.33, 108.72 and 112.19 ms per hash with about 64 MiB allocated per operation. These are serial run averages. They do not establish peak resident memory or production capacity.

Auth requests share a seven-second operation deadline including body reads and pool acquisition. The two hashing slots are released synchronously after Argon2id returns, including when a request is canceled. Malformed credentials use the same dummy profile as missing records. Audit events contain only the action, outcome and server request ID. The migration runner validates unique four-digit versions and sorts across all directories for each plane before applying that plane.
