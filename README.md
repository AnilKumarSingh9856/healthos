# HealthOS

Engineering foundation — synthetic development data only. No clinical or production deployment authorized.

Development flow: `backend-dev` → `staging` → `main`. See [CONTRIBUTING.md](CONTRIBUTING.md). Main is reserved for approved live releases. Confidential documents, secrets and patient data must remain outside this public repository.

## Run Build 00 locally

Use the pinned Go toolchain in `backend/go/go.mod`, Make, Bash, Docker with Compose v2, GNU timeout and Python 3 with venv. Run these commands from the repository root.

```bash
make check
make lint
health_env=$(mktemp -d)
python3 -m venv "$health_env"
source "$health_env/bin/activate"
python3 -m pip install --only-binary=:all: -r scripts/health-requirements.txt
make foundation-verify
```

The standalone smoke test builds and stops its own API container on a temporary loopback port. Liveness returns 200 and unconfigured readiness returns 503. To explore the probes directly, run `go -C backend/go run ./cmd/api` with the default local configuration and visit [liveness](http://127.0.0.1:8080/healthz) or [readiness](http://127.0.0.1:8080/readyz). For a running Compose API with both PostgreSQL pools, `make health-verify` checks port 18080 and expects readiness 200.

See [Build 00 verification](docs/engineering/build-00.md) for the tested configuration and open gates.

## Local API documentation

On a fresh or approved development database, run `make dev` and open [Swagger UI](http://localhost:18080/docs). This command applies database migrations. Use the [reviewed upgrade procedure](docs/engineering/build-00.md#database-review-and-proposed-change-window) before starting an older database.

Select **Identity** or **Health**. Use **Sign in with ZITADEL** for authenticated requests with a synthetic account. See the [OpenAPI guide](contracts/openapi/README.md#swagger-ui-in-development) for session testing and contract verification.

## Backend directory guide

See [Backend architecture and directory map](docs/architecture/backend-structure.md) for the documented target layout, existing-to-target transition, ownership boundaries and design patterns. README-only directories are planned, not implemented. Confidential product requirements remain private.
