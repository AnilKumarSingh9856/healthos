# Local ZITADEL runbook

Development identity provider only; synthetic accounts, loopback HTTP, and no production configuration. The exact browser and verifier issuer is `http://localhost:18081`; callback remains `http://localhost:18080/api/v1/auth/callback`.

1. `make idp-secrets` creates local ZITADEL-only credentials once with restricted file permissions; it leaves the Keycloak credentials untouched.
2. `make idp-up` starts the existing PostgreSQL service, provisions only the dedicated ZITADEL database role/database, starts ZITADEL, Login V2 and the loopback reverse proxy, and performs public discovery/JWKS verification.
3. Use `http://localhost:18081/ui/console` for the ZITADEL administration console. The initial admin is `healthos-admin@localhost`; read `.secrets/zitadel_admin` locally and privately. Change the password at first login. Never paste or log credentials.
4. Configure the HealthOS public OIDC application with Authorization Code, PKCE S256, exact callback `http://localhost:18080/api/v1/auth/callback`, OpenID/profile/email scopes, no implicit flow or wildcard redirects, and explicit registration policy. ZITADEL-generated client IDs must be installed through the supported provisioning flow before enabling API login. No ZITADEL database editing is allowed.
5. Run `make idp-verify`, `make idp-status`, and the configured live identity tests. Review logs privately; never use `docker compose config` or inspect output where it may reveal environment credentials.

The master key must remain stable for the lifetime of the initialized instance and be backed up with the ZITADEL database. The isolated `healthos_zitadel` database must not replace or share tables with either HealthOS database. Do not remove Keycloak's database, role, local credentials or volume while rollback remains in scope.

Production readiness requires HTTPS, pinned image digests and security review, operator/admin hardening, tested backups/restores and upgrades, capacity/HA decisions, and legal review of AGPL-3.0-only obligations. No production runtime is enabled here.
