# HTTP API contracts

The [health contract](health.yaml) covers process liveness and PostgreSQL readiness. The [CORE-01 contract](core-01-identity.yaml) covers identity and session endpoints.

## Responsibility
Canonical OpenAPI specs.

## What belongs here
Operational probes and approved versioned module APIs.

## Design pattern
API-first contracts.

## Boundary rules
Document auth, authorization, errors and versioning; no actual tokens or real examples.

## Completion evidence
Follow the [Build 00 instructions](../../README.md#run-build-00-locally) to install the test-only validators. Both `make foundation-verify` and `make health-verify` validate the OpenAPI document and compare live status codes, JSON shapes, representation headers, request IDs and router errors. The first checks the standalone process. The second requires a ready Compose API.

## Swagger UI in development

On a fresh or reviewed development database, `make dev` starts the API with [Swagger UI](http://localhost:18080/docs). Use `localhost` consistently for the ZITADEL callback and same-origin checks. The **API** selector switches between [Identity](http://localhost:18080/openapi/identity.yaml) and [Health](http://localhost:18080/openapi/health.yaml). Relative server URLs use the origin serving the contract. When importing a file into another client, set the base URL to `http://localhost:18080`.

Use **Sign in with ZITADEL** with a verified synthetic account. After returning to the docs, expand `GET /api/v1/me` and choose **Try it out** and **Execute**. The browser sends the existing HttpOnly cookie. A 401 indicates that the API did not accept a session. Never paste a cookie, provider code or token. Writes affect the local database and logout revokes the session. Provider redirects and callbacks are documented without interactive execution. Open [security settings](http://localhost:18080/api/v1/me/security-settings) or [contact settings](http://localhost:18080/api/v1/me/contact-settings) directly in the signed-in browser.

The Go API registers these routes only in a development container. Docker builds the UI from the checksum-pinned Swagger UI distribution and Compose mounts this directory read-only. Only the two declared YAML files are exposed. Restart the API after changing a contract. No external validator, CDN, additional service or CORS exception is required.

With the validation environment from the [root instructions](../../README.md) active, run `make health-verify` against the running Compose stack. It validates both specifications, checks the served bytes against these files and verifies the UI asset headers alongside the probe tests.
