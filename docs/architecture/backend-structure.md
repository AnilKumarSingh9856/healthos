# Backend architecture and directory map

**Status:** Owner-requested directory reservation; implementation and release gates remain unchanged. This is a public-safe technical scaffold, not the confidential product specification or 104-module register.

## Navigation
- [Go backend](../../backend/go/README.md)
- [Entry points](../../backend/go/cmd/README.md)
- [Bootstrap](../../backend/go/internal/bootstrap/README.md)
- [Technical platform](../../backend/go/internal/platform/README.md)
- [Shared primitives](../../backend/go/internal/shared/README.md)
- [Business domains](../../backend/go/internal/domains/README.md)
- [Migrations](../../backend/go/migrations/README.md)
- [Test suites](../../backend/go/tests/README.md)
- [Contracts](../../contracts/README.md)
- [Infrastructure](../../infrastructure/README.md)
- [Future AI](../../intelligence/README.md)
- [Future specialist processing](../../processing/README.md)

## Dependency direction
```mermaid
flowchart TD
  CMD[cmd/api and cmd/worker] --> B[bootstrap]
  B --> A[domain adapters]
  B --> P[platform adapters]
  A --> U[application use cases and ports]
  U --> D[domain rules]
  A --> P
  U --> S[small shared primitives]
  D --> S
```

Domain code never imports HTTP, pgx, Kafka or provider SDKs. Application declares needed interfaces; concrete adapters implement them. Bootstrap wires dependencies explicitly. A context may consume another context's deliberately exported contract, not its private tables or internal implementation. A folder is not a microservice.

## Reserved domain locations
- [Universal Identity](../../backend/go/internal/domains/identity/README.md) — proposed boundary, not module approval.
- [Tenancy](../../backend/go/internal/domains/tenancy/README.md) — proposed boundary, not module approval.
- [Organizations](../../backend/go/internal/domains/organization/README.md) — proposed boundary, not module approval.
- [Membership](../../backend/go/internal/domains/membership/README.md) — proposed boundary, not module approval.
- [Authorization](../../backend/go/internal/domains/authorization/README.md) — proposed boundary, not module approval.
- [Audit](../../backend/go/internal/domains/audit/README.md) — proposed boundary, not module approval.
- [Privacy and consent](../../backend/go/internal/domains/privacy/README.md) — proposed boundary, not module approval.
- [Platform governance](../../backend/go/internal/domains/governance/README.md) — proposed boundary, not module approval.
- [Professional directory](../../backend/go/internal/domains/professional/README.md) — proposed boundary, not module approval.
- [Patient](../../backend/go/internal/domains/patient/README.md) — proposed boundary, not module approval.
- [Service catalog](../../backend/go/internal/domains/catalog/README.md) — proposed boundary, not module approval.
- [Scheduling](../../backend/go/internal/domains/scheduling/README.md) — proposed boundary, not module approval.
- [Clinical records](../../backend/go/internal/domains/clinical/README.md) — proposed boundary, not module approval.
- [Medication](../../backend/go/internal/domains/medication/README.md) — proposed boundary, not module approval.
- [Diagnostics](../../backend/go/internal/domains/diagnostics/README.md) — proposed boundary, not module approval.
- [Referrals](../../backend/go/internal/domains/referrals/README.md) — proposed boundary, not module approval.
- [Communication](../../backend/go/internal/domains/communication/README.md) — proposed boundary, not module approval.
- [Billing](../../backend/go/internal/domains/billing/README.md) — proposed boundary, not module approval.
- [Payments](../../backend/go/internal/domains/payments/README.md) — proposed boundary, not module approval.
- [Subscriptions](../../backend/go/internal/domains/subscriptions/README.md) — proposed boundary, not module approval.
- [Workflow automation](../../backend/go/internal/domains/automation/README.md) — proposed boundary, not module approval.
- [Integrations](../../backend/go/internal/domains/integration/README.md) — proposed boundary, not module approval.
- [Pharmacy operations](../../backend/go/internal/domains/pharmacy/README.md) — proposed boundary, not module approval.
- [Care delivery operations](../../backend/go/internal/domains/care/README.md) — proposed boundary, not module approval.
- [Insurance](../../backend/go/internal/domains/insurance/README.md) — proposed boundary, not module approval.
- [Enterprise operations](../../backend/go/internal/domains/enterprise/README.md) — proposed boundary, not module approval.
- [Shared business operations](../../backend/go/internal/domains/operations/README.md) — proposed boundary, not module approval.
- [Files](../../backend/go/internal/domains/files/README.md) — proposed boundary, not module approval.
- [Reporting and analytics](../../backend/go/internal/domains/reporting/README.md) — proposed boundary, not module approval.
- [Studio](../../backend/go/internal/domains/studio/README.md) — proposed boundary, not module approval.
- [Marketplace](../../backend/go/internal/domains/marketplace/README.md) — proposed boundary, not module approval.
- [Developer platform](../../backend/go/internal/domains/developer/README.md) — proposed boundary, not module approval.
- [AI orchestration and governance](../../backend/go/internal/domains/ai/README.md) — proposed boundary, not module approval.

Each domain reserves domain/, application/ and adapters/. Create concrete adapter subpackages only for approved use cases. CORE-01 Universal Identity has explicit development-only authorization; this does not authorize implementation of other reserved domains. Domain groupings can accommodate several logical modules, and do not replace the private dependency register.

## Current-to-target transition
| Current source | Target responsibility | Condition |
|---|---|---|
| cmd/api/main.go | bootstrap + config + HTTP lifecycle | Preserve health/readiness and startup behavior |
| cmd/worker/main.go | bootstrap + platform/worker | Preserve shutdown and delivery semantics |
| platform/database/pool.go | config + database pools/transactions | Verify credentials and privileges |
| platform/httpserver/router.go | router, handlers, middleware, response | Contract parity and negative tests |
| platform/events/kafka.go | messaging/kafka | Broker integration and recovery |
| platform/events/store.go | outbox/inbox plus synthetic probe handling | Duplicate, crash, replay and rollback evidence |
| infrastructure/postgres/migrate.sh | existing runner, potential cmd/migrate adapter | ADR and migration history compatibility |

No existing code moves in this documentation-only increment. This prevents import/Docker/CI breakage while the existing failed integration run is investigated. Existing package paths remain the source of truth until a reviewed refactor lands.

## Engineering rules
- Use net/http with Chi v5 in transport. Zerolog, Koanf v2, Validator v10 and explicit development-only Godotenv are approved for the upcoming configuration/logging refactor; pgx and franz-go remain the selected database and event adapters. Do not introduce unrelated frameworks or vendors by copying another repository.
- Keep code local to its owner; avoid giant shared model/service/repository registries.
- Go packages use short, lowercase names. README-only directories do not define packages. Do not create dummy Go code, empty interfaces or unused abstractions to fill them.
- Write unit tests next to implementation; put cross-package integration, contract and adversarial tests under tests/. Use synthetic data.
- No confidential documents, secrets or patient data in public GitHub. Full product scope and sequence remain private. No frontend scaffold in this change.
- Feature work requires explicit authorization, scope, contracts, data/security design and relevant gates. CORE-01 development implementation is owner-authorized; Build 00 production-readiness and release gates remain open.
- Commit backend-dev, verify and promote via PR to staging; main only for approved live release.

## Identity provider
ZITADEL is approved by ADR 0010. Development infrastructure is in [infrastructure/zitadel](../../infrastructure/zitadel/README.md). The Go adapter remains provider-independent and uses reviewed OIDC libraries. ZITADEL does not own HealthOS tenancy or healthcare authorization.

## Identifiers

Follow [ADR 0011](decisions/0011-identifiers.md): UUIDv4 internal IDs, immutable public IDs only for externally addressable resources, and separate human-readable business references. Reusable generation and parsing live in the focused [shared identifier package](../../backend/go/internal/shared/identifier/README.md); identity-specific models remain in CORE-01.

## Cost-conscious infrastructure and notifications
[ADR 0009](decisions/0009-cost-conscious-infrastructure.md) establishes the dependency and cost policy. Reuse the approved Go API/worker, PostgreSQL, Kafka and ZITADEL baseline. Keep notification orchestration in [communication](../../backend/go/internal/domains/communication/README.md), with provider connections owned by [integration](../../backend/go/internal/domains/integration/README.md) and technical delivery adapters in platform. Prefer tenant-owned provider accounts where eligible, and explicit metering/budget controls for HealthOS-managed delivery. No new runtime or paid provider without documented justification and approval. Reserved directories do not authorize infrastructure deployments.
