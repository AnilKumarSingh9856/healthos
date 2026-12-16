# Build 00 engineering foundation

## Build 00.1 hardening on 2026-12-16

This checkpoint supersedes the earlier local results below. The working tree started clean at `5f062a0` on `backend-dev`, equal to the fetched remote. The checks used Go 1.27.5, isolated Compose projects and synthetic integration accounts. The existing developer database stayed stopped. No release, original database upgrade, branch promotion or push was authorized.

### CI failure and correction

[Actions job 153605531312](https://github.com/AnilKumarSingh9856/healthos/actions/runs/49849770149/job/153605531312) failed at `make idp-up`. A fresh deployment reproduced HTTP 400 on OIDC app creation. The isolated provider returned gRPC code 3 and `PROJECT-msNebo`. ZITADEL v4.21.0 [validates the logout URL](https://github.com/zitadel/zitadel/blob/v4.21.0/internal/command/project_application_oidc.go#L267-L278) against its [default denylist](https://github.com/zitadel/zitadel/blob/v4.21.0/cmd/defaults.yaml#L1129-L1147). The original `api` name is unavailable before API startup and points at private Docker addresses when running. A second negative probe with the API running confirmed rejection. The [management field](https://github.com/zitadel/zitadel/blob/v4.21.0/proto/zitadel/management.proto#L9551-L9556) itself is supported.

The development callback is now `http://198.51.100.2:8080/api/v1/auth/backchannel-logout`. Only the API (.2) and ZITADEL (.3) join the internal TEST-NET-2 bridge. This gives the issuer a stable, non-public destination even when provisioning precedes API startup. The link adds no port or service. The denylist, signed logout verification, browser redirect, exact issuer, S256 and audience checks remain in force. The provisioning script logs only a bounded, allowlisted error classification. It rejects configuration drift. Use an authorized provider console or management API to review and update an old registration before running the suite. A client ID alone does not prove configuration read-back.

The fixed `198.51.100.0/29` range and loopback ports reserve one local stack per Docker daemon. A concurrent project failed network allocation during testing. Run fixtures sequentially on a clean daemon or use separate daemons. Stopping containers leaves the bridge allocated. Release only a disposable project's containers and networks with `docker compose --profile identity --profile events down` from its own checkout and environment. Preserve volumes and matching keys. Do not route this range externally or use this address for production.

The next failure occurred in the live test. The Go helper serialized a missing session DELETE body as JSON `null`, which returned HTTP 400. Sending a bodyless request matched the existing Python fixture and the signed notification revoked exactly the tested upstream session. The workflow now executes initial provisioning and repeats it during `make dev`.

### Local acceptance evidence

| Check | Result |
| --- | --- |
| `make check`, `go vet ./...`, `gofmt -l`, `git diff --check` | Passed, including shell syntax and three offline provisioning regressions for creation/reuse, drift rejection and filtered diagnostics. |
| `make lint` | golangci-lint v2.15.0 reported zero issues. Fixed three unchecked closes, a dead initial stage assignment and two diagnostics from the redundant status timestamp. The domain transition supplies the time. |
| `go mod tidy -diff`, `go mod verify`, `go build ./...`, tracked lock diff | Passed in `backend/go`. Module and checksum files unchanged. The workflow still checks both after tidy. |
| `go test -race -count=1 -json ./...` | 88 top-level passes, 0 failures. 14 database and 3 provider tests skipped without live configuration. |
| `bash scripts/identity-verify.sh` with local test DSNs and required live mode | All 17 passed on two isolated stacks, zero skips. Restricted control runtime, separate migrator cleanup, synthetic verification, real authorization code and signed logout. Fixture cleanup passed. |
| `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...` | No vulnerabilities reported. |
| Compose configuration, API and worker builds, `make foundation-verify`, `make health-verify`, `make idp-up`, `make dev`, `make idp-verify` | Passed. Verified standalone 503 and configured 200 readiness, production refusal, shutdown, both OpenAPI documents, event JSON syntax, console response, Login V2, issuer and JWKS. |
| `bash scripts/ci-identity-upgrade.sh`, PostgreSQL restart, `make db-verify`, `make db-check-existing` | Passed on isolated fixtures. Fresh and populated histories verified below. |
| `make kafka-verify-restart`, `make delivery-verify`, `bash scripts/kafka-recovery.sh` | Passed with synthetic events. |
| Hosted CI | Original run failed. The edited workflow awaits a separately authorized push and a new run. |

### Database review and proposed change window

The original cluster had a clean shutdown and no running user of its volume. A read-only mount supplied a complete 100,567,040-byte cold archive. SHA-256 verification passed before each restore. Two separate PostgreSQL 17.12 restores used temporary storage with networking disabled. These were rehearsals. The temporary local archive contains sensitive cluster state and does not provide durable, encrypted disaster recovery.

- The restored control ledger matched the repository SHA-256 values for 0001 through 0006 including original 0005. The first clone ran the existing migrator through 0010 and verified both ledgers, including tenant 0001 and 0002. Both users retained the same UUIDs, public IDs and exact issuer–subject mappings by ordered digest comparison. Historical ledger values stayed unchanged. A second restore recovered 0006 and both users.
- A clean populated 0004 fixture exercised corrected 0005, 0006, profile corrections in 0007, phone observations in 0008, security history in 0009 and provider session binding in 0010. It checked public ID backfill, preservation of multiple identities and profile data, verified contact provenance and revocation of an ambiguous legacy session. No historical SQL or checksum changed.
- Runtime roles could neither migrate nor access the opposite plane. RLS probes saw zero rows without context, one tenant at a time, denied cross-tenant writes and no context or data after rollback. Live repository tests included concurrency and transaction failure paths. This covers the foundation probe only.

**Approval required before upgrading the original.** Review the backup location, retention, restore access, downtime, legacy session policy and rollback owner. Keep writers stopped. If the cluster has changed, take and verify a new cold backup and rehearse that exact copy. Preserve matching credentials, bootstrap volumes and master key separately. Compare the restored ledger and identity digests again. Abort on unexpected versions, drift or a failed restore.

After explicit approval, confirm the project and volume, start PostgreSQL alone and run `docker compose run --rm --no-deps db-migrate` using the scoped migrators. Each migration uses an advisory lock and its own transaction. Run `make db-check-existing`, compare both ledgers and identity digests, then check readiness and synthetic sessions before reopening writes. Older sessions lack provider binding and still depend on local revocation or expiry. If checks fail, stop writers, retain the failed volume, restore the verified archive to a separate empty volume and validate 0006 with the matching application version and keys before an approved switch. Do not rewrite ledger rows or discard post-cutover writes.

### Kafka recovery

In an isolated checkout with its own secrets, set `COMPOSE_PROJECT_NAME=hos001-<unique lowercase alphanumeric suffix>` and `HEALTHOS_DISPOSABLE=1`. The local populated upgrade script requires a clean checkout with no secrets, custom Compose files or existing project PostgreSQL volume. Run that fixture first. Run the event commands in the table in order. The recovery script deliberately stops the broker, changes group membership and kills the isolated worker. Keep it out of shared environments.

- The broker replayed both acknowledged records in order before and after recreation on retained storage. Forced republish yielded two observed offsets and one effect.
- Group membership stabilized at one, two and one. Delivery continued across the changes. One partition limits this test to a single active partition owner.
- An event seeded during the outage acquired a failed attempt and stayed unpublished. The worker restarted and resumed delivery after broker recovery. A claim may have to wait for its 60-second lease. Extended failures can reach quarantine after eight failed attempts.
- A test-only transaction blocked the final observation insert inside the consumer transaction. SIGKILL before acknowledgement left no effect and no advanced group offset. Restart delivered one effect and advanced exactly one offset. The controller alone inspected locks. No production fault hook was introduced.

Remaining risks include single-broker storage loss, longer outages, quarantine recovery, concurrent partition load and a crash after database commit but before offset commit. Duplicate republish exercises idempotency separately. No production durability or recovery-time guarantee follows.


### Container and dependency review

Trivy 0.77.0 scanned local Docker image archives offline with the 2026-12-16 vulnerability and Java databases. The initial Kafka scan required the Java database. The successful scan included JARs. The counts are package findings, including repeated CVEs across packages. The component column counts top-level CycloneDX entries. Digest values are observed SHA-256 registry digests or local image IDs for the two builds.

| Image | Components | Critical | High | All severities | SHA-256 |
| --- | ---: | ---: | ---: | ---: | --- |
| API | 61 | 0 | 0 | 0 | `dffb40b77fe22a5e9c6d3c712457628a44eac0c4b60485aac5573f002346b6f5` |
| Worker | 61 | 0 | 0 | 0 | `c65f90c1a3b12f45a4766538d7cbf2601f115ed57f4849e82aa3cdd15e7f1382` |
| postgres:17.12-bookworm | 161 | 4 | 135 | 708 | `1eff563f6c868b9b433566e9f3cf6e5c79fbd3b95bf70ec7277d376cdbfc50d7` |
| apache/kafka:4.4.0 | 165 | 1 | 20 | 59 | `833b867a9585a141da455dc2b57431c65cbccb27f11c91f694444cca9f777e0f` |
| ghcr.io/zitadel/zitadel:v4.21.0 | 238 | 0 | 9 | 14 | `07029b6b0690a089f4f518f6c0ef8a9b9ec30045a2514af139de4170e7b933c4` |
| ghcr.io/zitadel/zitadel-login:v4.21.0 | 334 | 0 | 29 | 58 | `1a549d603810df9086c54b95c30f2d1a9e38f7e85a8dc30aa650f18eb5dcf24c` |
| traefik:v3.7.7 | 373 | 1 | 53 | 130 | `1cb3845d7a05e1473c9086351426597e911db49db382b6e4769f9b0744962ac8` |
| golang:1.27.5-bookworm (builder) | 225 | 5 | 234 | 2407 | `d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f` |

Trivy reported critical findings in Traefik (CVE-2026-88007), Kafka's brotli-libs, PostgreSQL image packages and the build image. ZITADEL and Login V2 also had high findings. Prioritize proxy exposure and vendor fixes, evaluate reachability and retest candidate images before approving digests. No image upgrades were applied. A separate Syft v1.57.2 Kafka inventory scanned with Trivy reported 22 findings including eight high. Inventory methods differ. The direct scan above remains the acceptance baseline.

For reproduction, use a private output directory, export each image with `docker image save`, and use Trivy `aquasec/trivy@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36`. Preload both databases with `image --download-db-only` and `image --download-java-db-only`. Mount only the output directory and cache, run as the file owner with networking disabled during analysis, and use the following arguments for each archive.

```sh
trivy image --cache-dir /scan/cache --skip-db-update --skip-java-db-update --offline-scan \
  --input /scan/image.tar --format json --list-all-pkgs --scanners vuln --output /scan/image.json
trivy convert --format cyclonedx --output /scan/image.cdx.json /scan/image.json
```

The private report set includes SHA-256 checksums. Go locks verified unchanged and CI actions use commit references. Image tags remain mutable. The linter and Python tools pin their direct versions separately from application dependencies. Approval still needs digest enforcement, review of transitive tool dependencies and vulnerability triage.

The API and worker run non-root with read-only roots, dropped capabilities and no privilege escalation. PostgreSQL and Kafka are internal in the base configuration. The CI override exposes a temporary loopback database port for restricted tests. No Docker socket is mounted. ZITADEL and Login V2 still run as root with DAC_OVERRIDE. The Login PAT expires in 2099, the login cookie secret enters through an environment file and complete loss of the development secret set risks generation of replacement keys. Keep secrets and bootstrap storage private, recover existing keys before startup, shorten and rotate credentials and review container privileges before release. Never print rendered secret-bearing configuration.

### Decision

Local functional checks passed. The developer database change, a passing remote run, image remediation, credential hardening, durable recovery controls and production review remain open. ADRs 0009 and 0010 still apply. No new service, datastore, identity provider or product scope was introduced.

## Historical local restart on 2026-12-16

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
