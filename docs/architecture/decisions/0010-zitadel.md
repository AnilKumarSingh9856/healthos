# ADR 0010: ZITADEL as HealthOS identity provider

Status: owner-approved replacement for ADR 0008; development cutover implementation in progress. Production and release gates remain open.

## Decision
Use self-hosted ZITADEL `v4.21.0` with the official API and Login V2 images as the independently deployed identity provider. Preserve Go's `coreos/go-oidc/v3` and `golang.org/x/oauth2` adapter and the existing CORE-01 contracts and database schema. Keycloak ADR 0008 is retained as historical and superseded.

The owner explicitly authorized this provider replacement. The selection is based on a maintained standards-based OIDC provider, supported self-hosting, an official Compose deployment path, Login V2, and the ability to share HealthOS's existing PostgreSQL server without sharing its database or roles. No paid service is purchased or activated.

## Responsibility boundaries

ZITADEL owns credentials, primary authentication, MFA, passkeys, recovery, provider SSO sessions, supported login policies and signing keys. HealthOS owns immutable universal user UUIDs, exact trusted `(issuer, subject)` identity mappings, product profiles and account state, server-side application sessions, tenants, organizations, memberships, permissions, consent, audit and healthcare business logic. ZITADEL organizations, projects and roles are not HealthOS tenant or authorization models. HealthOS application logout continues to revoke the HealthOS session only; provider SSO logout is a distinct action and is not silently added.

## Topology and isolation

Development runs the ZITADEL API and Login V2 official images, plus a pinned Traefik reverse proxy. The proxy routes `/ui/v2/login` to Login V2 and all other HTTP/2/gRPC and OIDC paths to the API. It publishes only loopback port 18081 and has no Docker socket mount. Browser authentication and backend discovery use the exact issuer `http://localhost:18081`; the API's internal route traverses the proxy while preserving the public host and issuer. HTTP is for loopback development only. Production requires TLS and production topology review.

ZITADEL gets the dedicated `healthos_zitadel` database and isolated `zitadel_app` role on the current PostgreSQL instance. It cannot connect to `healthos_control` or `healthos_tenant`, and HealthOS database roles cannot connect to its database. PostgreSQL and Kafka remain on internal project networks. No Redis, MongoDB, extra database server or new HealthOS runtime is introduced.

## Release and resource tradeoffs

Official ZITADEL documentation says test environments can run at 1 CPU and 512 MiB; the Compose guide requires at least 2 GiB machine memory for the complete stack. Local container budgets are 1.5 GiB for the API, 512 MiB for Login V2, 128 MiB for Traefik, in addition to PostgreSQL and HealthOS services. These are starting limits, not capacity evidence. Self-hosting removes a required per-user identity subscription but leaves patching, availability, monitoring, backup, recovery and incident response to HealthOS. Do not enable production traffic based on these development limits.

## Licensing

The ZITADEL repository declares AGPL-3.0-only generally and lists specific Apache-2.0 and MIT exceptions; the Login V2 app is MIT. Before production, legal counsel must determine obligations for container use, modifications, network deployment, distribution and any combined works. Commercial licensing may be discussed if required, but this ADR does not authorize a purchase or paid service activation.

## Provider independence

Identity domain and application ports remain independent of provider-specific APIs. OIDC issuer, client and redirect values are configuration; provider-specific provisioning and operational checks stay under `infrastructure/zitadel` and its adapter boundary. No ZITADEL database table access, provider SDK in the domain, custom protocol, password hashing, token verification or cryptography is permitted.

## Migration and rollback

Current HealthOS identity mappings use the issuer+subject pair and internal UUIDs. The existing control database was inspected read-only: it contains two user/identity mappings, both with per-test issuers under the reserved `.invalid` domain (`rollback.synthetic.invalid` and `integration.synthetic.invalid`). This confirms the mapped identities are synthetic fixtures, not persistent provider identities. Do not link by email. Recreate controlled synthetic ZITADEL fixtures and preserve the original internal UUIDs when testing their replacement subject mappings; no migration of real users or patient data is authorized. No email, username or display-name linking is permitted. Existing HealthOS UUIDs and tables remain unchanged. If persistent identities are later found, require verified ZITADEL subjects and an explicit reviewed mapping preserving original HealthOS UUIDs; migrate through supported provider APIs, not database copying.

Retain the existing Keycloak database, role, volumes and ignored local credentials. Rollback stops ZITADEL, restores the prior backend-dev configuration, and starts the preserved Keycloak service only through an explicitly controlled temporary overlay. Keep both provider datasets until mapping review; do not destroy volumes or silently remap users. Rollback must preserve application-session semantics and must not merge accounts by email.

## Verification and remaining work

The official documentation confirms PostgreSQL 14–18 support (including HealthOS PostgreSQL 17), Docker Compose v2 support, HTTP/2-capable proxy requirements, and Login V2 deployment. ZITADEL `v4.21.0` is a published stable release after `v4.20.8`, which fixed security advisories disclosed on 2026-12-01. Pin API and Login images together and verify image digests/advisories before staging. See [ZITADEL Compose deployment](https://zitadel.com/docs/self-hosting/deploy/compose), [database support](https://zitadel.com/docs/self-hosting/manage/database), [requirements](https://zitadel.com/docs/self-hosting/manage/requirements), [OIDC integration](https://zitadel.com/docs/guides/integrate/login/oidc), [v4.21.0 release](https://github.com/zitadel/zitadel/releases/tag/v4.21.0) and [licensing policy](https://github.com/zitadel/zitadel/blob/main/LICENSING.md).

Before this development increment is complete, verify image compatibility and security, first-time administrator access, idempotent project/application/client provisioning through supported APIs, exact discovery/JWKS, live PKCE login, first-time and concurrent HealthOS identity resolution, synthetic profile/session cases, persistence across recreation, and required CI execution. Keep production runtime disabled until Build 00 and release gates are satisfied.
