# ADR 0008: Keycloak as HealthOS identity provider

Status: owner-approved technology decision, development source configuration committed; runtime and product implementation gates remain open.

## Decision and rationale
Restore Keycloak as the independently deployed identity provider. Supersede earlier exclusions in ADR 0001, 0005 and 0007. Use the official Quarkus-based Java image quay.io/keycloak/keycloak:26.8.2, a published release confirmed against the official release and Docker guide on 2026-12-13. Verify image digest and security advisories before staging. Java is a deployment dependency, not a new HealthOS application language. Preserve Go/Chi, PostgreSQL, Kafka and domain-first architecture.

Keycloak owns credential lifecycle, authentication flows, MFA/passkeys, token signing, federation and identity-provider sessions. CORE-01 owns internal immutable user UUID mapped to verified issuer+subject, account status and application session integration. CORE-02–05 own tenancy, organizations, membership and resource-level authorization. Never trust token roles or caller tenant IDs alone for PHI access. Never modify Keycloak tables directly or implement custom authentication protocols. Kafka may distribute minimized authorized identity events later; never use asynchronous events alone to enforce access revocation.

Local: one empty development realm (healthos-dev), separate PostgreSQL database and owner on current local instance, no real user/client seeds, loopback-only 18081, development mode, local-only generated credentials, optional profile, 1.5 GiB container budget. Realm is not a tenant; initial model is one shared realm for test identities, tenant membership in Go. Realm-per-tenant, white-label login, enterprise federation, custom domains and canonical issuer/backchannel setup require separate review. Production may require isolated database, HA, TLS, optimized image, admin network controls, MFA, audit and tested backup/restore.

Alternatives: custom Go authentication (rejected due to protocol/security maintenance burden), other managed or self-hosted IdPs (not selected). Keycloak's additional JVM memory, upgrades, availability and operational security responsibilities are accepted tradeoffs.

## Evidence required
Run local runbook and verify database isolation, credentials, realm persistence, image security and memory. Implement exact issuer/audience/signature/expiry validation and OIDC authorization-code + PKCE with reviewed libraries and server-side sessions only after design gates. No product identity code or deployment authorized by this ADR. Build 00 remains open; previous dependency-lock and database/event integration failures remain outstanding. No staging/main promotion before verification.

References: https://www.keycloak.org/2026/11/keycloak-2682-released ; https://www.keycloak.org/getting-started/getting-started-docker ; https://www.keycloak.org/server/containers ; https://www.keycloak.org/server/configuration-production .
