# HTTP API contracts

The [health contract](health.yaml) covers process liveness and PostgreSQL readiness. The [CORE-01 contract](core-01-identity.yaml) is verified separately.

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
