# Build 00 engineering foundation

## Local restart on 2026-12-16

The checkout began clean on `backend-dev` at `09a1f58`. This checkpoint covers the local working tree. The previous checkpoint below describes an older stack. ADR 0010 supersedes the Keycloak decision. This run exercised the foundation separately from all identity-provider configuration.

### API decisions

Keep the existing modular monolith, Go 1.27.5, net/http, Chi v5 transport and explicit registration per ADRs 0006 and 0007. No new runtime component or Go dependency is required. The API process owns both restricted pgx pools and runs deferred cleanup even on startup errors. The worker waits for both goroutines before closing clients and preserves concurrent failures. Koanf loads safe defaults and environment overrides. Explicit local development dotenv values stay in the configuration object. Production startup remains disabled.

The [OpenAPI 3.0.3 contract](../../contracts/openapi/health.yaml) keeps the two operational probes public and unversioned.

| Probe | GET result | Scope |
| --- | --- | --- |
| `/healthz` | 200 with `{"status":"ok"}` | Process response, independent of dependencies |
| `/readyz` | 200 with `{"status":"ready"}` | Control and tenant pools both answered in one three-second context |
| `/readyz` | 503 with `{"status":"unavailable"}` | Missing check, cancellation, timeout or pool failure |

HEAD returns the same status and representation length with no body. The probes issue server-generated request IDs, disallow caching and MIME sniffing, and omit dependency details. Readiness covers connectivity only. A green probe cannot establish the migration level, broker health, provider availability or product authorization.

### Reproduction and evidence

Follow the [root instructions](../../README.md#run-build-00-locally) for the isolated smoke test. The Python requirements are test tooling only. They validate the document and live response schemas outside the application image. The workflow runs the standalone contract check before infrastructure integration and checks the ready API after startup. Required live identity and dependency lock gates remain separate.

| Local check | Observed result |
| --- | --- |
| `make check`, `go build ./...`, `go mod tidy -diff`, `go mod verify` | Passed, including shell syntax, gofmt across tests, vet and race checks. Module files unchanged. |
| `go test -race -count=1 -json ./...` | 88 top-level tests passed, 17 skipped, 0 failed. Skips comprised 14 PostgreSQL identity tests and 3 live provider tests without fixtures. |
| `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` | No vulnerabilities reported by this scan. |
| `golangci-lint` v2.15.0 | Zero issues under `./cmd/...`, `./internal/platform/...` and `./internal/shared/...`. The installed v2.12.2 could not read Go export data. |
| Compose validation and API/worker builds | Passed with Docker Engine 29.1.3 and Compose v2.24.5. The standalone check uses the same Compose build cache after a slow dependency download with the legacy builder. |
| `make foundation-verify` | Passed with no mounted credentials. Checked production rejection, OpenAPI, loopback GET/HEAD, unconfigured 503, 404/405, container healthcheck and clean SIGTERM exit. |
| `make db-verify` and `make db-check-existing` on an isolated project | Fresh migration and repeat verification passed, including role boundaries, cross-plane denial, RLS and rollback. |
| Live API with isolated control and tenant pools | `make health-verify` passed. Stopping only the fixture database left liveness at 200 and changed readiness to 503. Restart restored 200 on the same API process. |
| `make kafka-verify` and `make delivery-verify` | Ordered replay and republish passed with one durable synthetic effect. |

### Open acceptance criteria

- The original local `make db-check-existing` failed at control migration 0007. A version-only query confirmed 0001 through 0006 were present. The checkout includes 0007 through 0010. Preserve that volume and back it up before a reviewed upgrade. The isolated installation does not establish that populated upgrades or restoration work on this volume.
- Full lint reported six diagnostics across CORE-01. Three test response closes are unchecked, an OIDC diagnostic stage assignment is ineffective, and the PostgreSQL adapter overwrites a time argument (two related diagnostics). Identity work and live ZITADEL fixtures are outside this restart.
- The revised workflow has not run remotely. Populated upgrade CI, image digest review, image scanning, SBOM, backup restoration, crash-before-ack, broker outage and rebalance tests, production security and release reviews remain open. No staging or live promotion is authorized.

## Historical checkpoint from 2026-12-13

Verification evidence recorded on 2026-12-13. This checkpoint reports local engineering checks only. It does not establish production readiness or authorize staging/live release.

## Environment and repository state

- Host `go version` reported Go 1.27.1; `go.mod` requires Go 1.27.5. `GOTOOLCHAIN=auto` downloaded and used Go 1.27.5 for dependency, format, vet, race, build, and vulnerability checks.
- Docker Engine 29.1.3 and Docker Compose v2.24.5 were available. Docker commands required local daemon access.
- The latest `origin/backend-dev` policy commit `b4c93ff` was fetched and reconciled with local work using normal Git history. No history reset or force operation was used. The authentic Go lock is included with this stabilization increment.
- `.secrets` contains ignored, mode-restricted local development credentials. Values were not displayed or added to documentation.
- HealthOS PostgreSQL, Kafka, API, worker, and Keycloak containers/volumes were used. No unrelated containers or existing volumes were deleted.

## Go foundation

`backend/go/go.sum` was generated by Go 1.27.5 using `go mod tidy`; `go mod verify` reported `all modules verified`. The approved Zerolog, Koanf, Validator, and Godotenv dependencies now have initial platform integrations. API and worker startup use validated configuration and structured JSON logging. Current log call sites emit static operational messages and non-secret service/address fields; they do not log raw errors, credentials, environment values, or event payloads. Dotenv loading is explicit development-only opt-in and is rejected in containers. The Docker build copies the module lock and verifies dependencies instead of generating a lock during image build.

Commands completed successfully:

```text
make check                                  # gofmt, go vet ./..., go test -race ./...
go build ./...                              # from backend/go
go mod verify                               # all modules verified
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
docker compose build api worker             # final dependency lock; passed
```

The first vulnerability scan found reachable `GO-2025-3900` through `github.com/go-viper/mapstructure/v2@v2.3.0`, used by Koanf unmarshalling. The dependency was updated to v2.4.0, then formatting, vet, race tests, build, module verification, and the scan were rerun. The final scan reported no vulnerabilities in reachable code (one module advisory remained in the module graph but was reported as not called by this code).

## PostgreSQL

`make db-verify` and `make db-check-existing` passed. Provisioning created/verified separate control, tenant, and Keycloak database roles and planes. Both foundation migrations applied and checksum verification passed on the existing database. Restricted-role connectivity, cross-plane access denial, synthetic tenant RLS checks, and transaction rollback checks passed. No real or patient data was used.

## Kafka and durable delivery

`make kafka-verify` passed synthetic topic configuration, acknowledged publishing, and exact partition-order replay. `make kafka-verify-restart` passed the same replay after Kafka container recreation; the records remained available from the existing HealthOS Kafka volume.

`make delivery-verify` passed its synthetic outbox publish, worker/consumer, inbox, republish, and duplicate-effect check with one durable effect. The worker image build also ran module verification, vet, tests, and compiled the API and worker binaries.

The existing GitHub Actions failure was reproduced locally: Kafka 4.4's console consumer printed a deprecation warning to stdout when invoked with `--consumer-property`, contaminating the captured record output and causing the exact payload/partition comparison to fail. `scripts/kafka-smoke.sh` now uses `--command-property`/`--producer-property`; the local Kafka checks above pass. Earlier workflow runs also failed the dependency-lock gate because `go.sum` did not exist in the checked-out commit. The lock is now included in this stabilization increment. Before the stabilization push, GitHub Actions API queries returned no runs for fetched commit `b4c93ff`. After push, Build 00 verification run 11 for `7fd2402` and documentation follow-up run 12 for `dc98da3` both completed successfully; all steps passed, including database/event integration and the dependency-lock gate.

## API

`make dev` built and started the API against the local PostgreSQL foundation. `GET /healthz` and `GET /readyz` both returned 200. With only the HealthOS PostgreSQL container stopped, readiness returned 503; after PostgreSQL recovered, readiness returned 200. Liveness remained independent of database availability.

## Keycloak

`make idp-up` and `make idp-verify` passed after adding the dedicated Compose `identity_access` bridge. The active host binding was `8080/tcp -> 127.0.0.1:18081`. Keycloak is attached to the existing internal `database` and `identity` networks plus the project-scoped `healthos_identity_access` network; PostgreSQL and Kafka remain on their existing internal networks. `docker network inspect` confirmed those three networks are internal and the access network is a non-internal bridge. Host-side discovery returned the exact issuer and JWKS URI and public signing keys.

For persistence verification, I recorded the public JWKS key identifiers/types, recreated only `healthos-keycloak-1` with `--no-deps --force-recreate`, reran `make idp-verify`, and compared the key metadata. Both public signing keys persisted, and the exact realm issuer/JWKS endpoint remained available. No PostgreSQL volume or credentials were reset. No authenticated application OIDC flow or live users were tested.

The local secret-volume guard was tested in a temporary fixture with missing/empty volume, custom Compose project volume, nonempty volume, Docker volume-list error, read-only mount inspection error, and unreadable `.secrets` directory cases. It generated secrets only when no exact project PostgreSQL volume existed or the existing volume was confirmed empty; it failed closed for existing nonempty volumes and inspection/permission errors. Secret values were not printed.

## Remaining blockers and risks

- Verify the dependency-lock gate and all workflow jobs on the pushed backend-dev commit before promotion.
- Run a browser-based admin-console check and an approved authorization-code/PKCE test-client flow; current checks cover public discovery/JWKS only.
- No image digest pinning audit, container/image vulnerability scan, SBOM, migration rollback test, backup/restore test, crash-before-ack test, outage/rebalance stress test, or production security review was run.
- No authenticated OIDC authorization-code/PKCE smoke test was run; no runtime identity/client or product module was implemented.
- Synthetic RLS checks verify the current foundation fixture only. They do not establish complete product tenant isolation or clinical, regulatory, client, or production approval.
- Build 00 production-readiness and owner-approval gates remain open. These local checks do not authorize staging/live promotion or close release gates.

## Cost-conscious architecture policy

ADR 0009 was fetched from `origin/backend-dev` at `b4c93ff` and its guidance is present in this worktree, together with the upstream cost-policy README and PR guidance. This stabilization adds only a project-scoped Docker bridge network for the existing local Keycloak container; it adds no runtime service, datastore, billable provider, or paid integration. PostgreSQL and Kafka remain attached only to their existing internal networks. The cost and provider-independence requirements in [ADR 0009](../architecture/decisions/0009-cost-conscious-infrastructure.md) remain in force.

## Development-only implementation boundary

Following explicit owner authorization on 2026-12-13, approved vertical slices may be implemented on `backend-dev` using synthetic data while Build 00 production-readiness and release gates remain open. This permits development code, migrations, contracts and local tests within the authorized module scope; it does not certify production safety or authorize staging/main deployment. Do not use external delivery in development by default or add infrastructure without the assessment and approved ADR required by ADR 0009.

Build 01 CORE-01 Universal Identity is the first authorized slice. Its module-specific design and evidence belong in [the CORE-01 design](../architecture/core-01-universal-identity.md), with implementation status in [Build 01](build-01-core-01.md). Requirements reconciliation, negative authentication cases, local Keycloak flow verification and production-readiness controls remain separate completion or release conditions.
