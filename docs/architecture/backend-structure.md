# Backend structure

## Go package conventions

The monorepo builds one API. See [ADR 0012](decisions/0012-modular-monolith.md) for ownership and deployment decisions.

```text
backend/go/
  cmd/api/                            process entry point
  internal/
    app/                              startup, wiring, healthcheck, shutdown
    modules/identity/
      internal/domain/                user model and invariant tests
      migrations/                     identity changes from version 0012
    platform/
      config/ database/ logging/ validation/
      httpserver/response/            transport and JSON contracts
    shared/audit/                     optional record metadata
    shared/apperror/                  stable errors
    shared/identifier/                UUIDs and public IDs
  migrations/control/                 bootstrap and immutable history
  migrations/tenant/                  bootstrap and isolation fixture
  tests/architecture/                 import rules
contracts/openapi/                     health contract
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

The runner applies historical control migrations followed by identity migrations using the same checksum ledger and advisory lock. Keep versions unique within the control database. Compose mounts both directories read-only. Missing module files fail the job. Tenant migration discovery is unchanged.

## Verification for Go changes

Run `make check`, `make lint` and `make db-verify` at the root. Run `go mod verify`, `go build ./...` and `go test ./...` from the Go module. Verify live health responses with and without database connectivity. Exercise fresh installation, populated upgrade, replay, permissions and rollback. Report unexecuted checks.
