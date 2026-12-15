# ZITADEL development identity provider

Development-only self-hosted ZITADEL `v4.21.0` uses the official `ghcr.io/zitadel/zitadel` and `ghcr.io/zitadel/zitadel-login` images. A pinned Traefik reverse proxy routes HTTP/2 and gRPC to the ZITADEL API and `/ui/v2/login` to Login V2. The proxy publishes only `127.0.0.1:18081` and does not mount the Docker socket. The browser issuer and Go verifier issuer are both `http://localhost:18081`; the API container routes that host through the proxy so discovery issuer checks remain exact.

ZITADEL owns credentials, authentication, MFA/passkeys, recovery and its SSO sessions. HealthOS keeps universal UUIDs, the exact issuer+subject mapping, profiles, application sessions, tenants, memberships, consent, audit and business authorization. ZITADEL organizations/projects/roles do not represent HealthOS tenancy or permissions. HealthOS logout continues to revoke only its application session.

Run `make idp-secrets`, then `make idp-up`, `make idp-verify` and `make idp-status`. Secret generation is idempotent, refuses partial secret sets, uses mode 0600 and does not print values. The 32-byte master key is persistent and must be backed up with the ZITADEL database; replacing it after initialization makes encrypted data unreadable. Do not delete or recreate the ZITADEL volume/database as part of routine resets. The previous Keycloak DB, role, volume and local credential files are retained for rollback; Keycloak is no longer in the active compose profile.

The shared PostgreSQL server remains on the internal database network. ZITADEL uses its dedicated `healthos_zitadel` database and `zitadel_app` role. It cannot connect to `healthos_control` or `healthos_tenant`; application and migration roles cannot connect to the ZITADEL database.

Before production consideration, pin image digests, complete a security review, set public HTTPS and trusted proxy configuration, configure restricted administrators and recovery, test backup/restore and upgrades, and obtain legal review of ZITADEL AGPL-3.0-only obligations. The separately licensed Login V2 source is MIT; ZITADEL repository exceptions include Apache-2.0 components. No paid service is enabled. Commercial licensing discussions are not a purchase or approval to activate paid services.

## Development limitations

Development uses loopback-only plain HTTP and synthetic accounts. Runtime production configuration remains disabled. Initial instance variables only apply to a fresh instance. The initial administrator is generated from the developer-local secret file; change it at first login. OIDC project/application provisioning and fixture creation must use ZITADEL supported APIs; never write ZITADEL tables directly. The existing control database contains two synthetic `.invalid` issuer mappings. Preserve their HealthOS UUIDs in synthetic fixture checks; ZITADEL subjects will differ. Never infer a mapping from email.

## Rollback

Stop the ZITADEL services with `make idp-stop`, restore the prior `HEALTHOS_OIDC_ISSUER` and Keycloak client configuration from the backend-dev revision if needed, and start the preserved Keycloak service using a separately reviewed temporary rollback overlay. Keep both provider databases, secrets and volumes intact until identity mappings have been reviewed. Since the provider issuer is part of each trusted identity key, rollback must not merge identities by email or username. Existing HealthOS internal UUIDs and schemas remain unchanged.
