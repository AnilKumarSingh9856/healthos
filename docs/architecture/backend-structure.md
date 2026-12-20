# Backend structure

## Go package conventions

The Go module lives in `backend/go`. Wire the process in `cmd/api`. Keep Chi in HTTP transport and database calls in PostgreSQL adapters. The identity domain owns the [user model](../../backend/go/internal/domains/identity/domain/model.go). Add packages when a use case needs them. Keep domain rules independent of transport, configuration and storage.

Use the shared [identifier policy](decisions/0011-identifiers.md) and follow the [infrastructure policy](decisions/0009-cost-conscious-infrastructure.md).

## Verification for Go changes

Run `make check`, `make lint`, then `go mod verify` and `go build ./...` from the Go module. Verify Docker startup and the live contract for HTTP changes. Exercise migrations on fresh and populated databases, including replay, permissions and rollback. Report any checks that did not run.
