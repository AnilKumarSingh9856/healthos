# ADR 0007: Pragmatic Go libraries

Status: owner-approved library direction; Chi source integration committed; remaining library integrations and verification pending.

## Decision
Keep Go's net/http server and public handler contracts. Adopt Chi v5 for route grouping, path parameters and middleware composition; pin v5.5.0 initially. Restrict Chi imports to HTTP transport packages. This supersedes ADR 0001's exclusion of Chi and the earlier standard-library-only logging direction. No change to PostgreSQL, Kafka, Docker-first, domain-first modular monolith ; Keycloak decision superseded separately by ADR 0008.

Adopt Zerolog for structured logging, Koanf v2 for typed configuration, go-playground/validator v10 for boundary validation, and Godotenv for explicit local-development .env loading. Add their versions and authentic checksum lock only when implementing those packages, not as unused dependencies. Keep business rules and permission checks independent of validation tags and provider SDKs. Use native constructors, not a framework or global service locator.

## Security and tradeoffs
These libraries reduce bespoke infrastructure work but add dependencies to maintain and review. Chi v5.5.0 includes fixes described by Go vulnerability reports GO-2026-6823 and GO-2026-6824 (https://pkg.go.dev/vuln/GO-2026-6823 and https://pkg.go.dev/vuln/GO-2026-6824). Do not use optional path-redirect or forwarded-IP middleware without a reviewed trust model. Run dependency and reachability checks for the actual selected versions before staging; no blanket claim of safety.

Configuration precedence: safe defaults, explicit local .env, runtime environment, mounted secret values for credentials. Never load local dotenv automatically in deployment. No default passwords, signing keys or production credentials. No secrets or PHI in logs. Operational logging is not audit persistence.

## Verification
Preserve GET/HEAD /healthz and /readyz, 404/405, safe errors and security headers. Existing tests plus explicit HEAD behavior tests must pass. No product identity routes added. Before promotion, generate and commit the authentic go.sum and tidy go.mod, run CI and fix existing database/event integration failures. The local Docker environment and new dependency verification are pending. Staging/main unchanged.
