# Local ZITADEL runbook

Development identity provider only; synthetic accounts, loopback HTTP, and no production configuration. The exact browser and verifier issuer is `http://localhost:18081`; callback remains `http://localhost:18080/api/v1/auth/callback`.

1. `make idp-secrets` creates local ZITADEL-only credentials once with restricted file permissions; it leaves the Keycloak credentials untouched.
2. `make idp-up` starts the existing PostgreSQL service, provisions only the dedicated ZITADEL database role/database, starts ZITADEL, Login V2 and the loopback reverse proxy, and performs public discovery/JWKS verification.
3. Use `http://localhost:18081/ui/console` for the ZITADEL administration console. The initial admin is `healthos-admin@localhost`; read `.secrets/zitadel_admin` locally and privately. Change the password at first login. Never paste or log credentials.
4. Configure the HealthOS public OIDC application with Authorization Code, PKCE S256, exact callback `http://localhost:18080/api/v1/auth/callback`, OpenID/profile/email scopes, no implicit flow or wildcard redirects, and explicit registration policy. `make idp-up` now provisions and verifies the generated development client ID through supported management APIs; `make dev` passes that ID to the API. For an already initialized instance without the first-run provisioning PAT, use the console to create a dedicated authorized development PAT and save it with mode 0600 as `.secrets/zitadel-provision.pat`. Never modify provider tables. No ZITADEL database editing is allowed.
5. Run `make idp-verify`, `make idp-status`, and the configured live identity tests. Review logs privately; never use `docker compose config` or inspect output where it may reveal environment credentials.

The master key must remain stable for the lifetime of the initialized instance and be backed up with the ZITADEL database. The isolated `healthos_zitadel` database must not replace or share tables with either HealthOS database. Do not remove Keycloak's database, role, local credentials or volume while rollback remains in scope.

Production readiness requires HTTPS, pinned image digests and security review, operator/admin hardening, tested backups/restores and upgrades, capacity/HA decisions, and legal review of AGPL-3.0-only obligations. No production runtime is enabled here.

The first-run provisioning PAT has a seven-day lifetime and is stored in an admin-only volume, not the Login V2 volume or application container. Rotate/revoke it through the provider after provisioning; the API needs only the public client ID. Local containers use the upstream root image configuration with only the additional DAC_OVERRIDE capability needed to read mode-0600 host-mounted secrets. Revisit non-root secret delivery and token lifetimes before production. Do not relax host secret permissions.

The supported Login V2 Session/Callback APIs can exercise real authorization codes in automated tests without scraping a Keycloak form. This is not a browser-rendering test of Login V2; browser acceptance remains separate. No real users are used.
