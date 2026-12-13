# Local Keycloak runbook

Prerequisites: reconciled backend-dev checkout, working Docker Compose, nonroot developer, openssl and Python 3. No host Java required. Synthetic data only.

```sh
make idp-up
make idp-verify
make idp-status
```

The first command starts the existing PostgreSQL foundation, generates a separate pair of ignored Keycloak secrets if needed, provisions healthos_keycloak with its restricted owner, verifies cross-plane grants, starts the official Keycloak image and verifies realm discovery/JWKS. Run only with HealthOS's dedicated local database. Existing Keycloak role passwords are never reset automatically. If secrets are lost, restore them; generated replacements will not authenticate to an existing role. Do not delete volumes or reset passwords casually.

Admin console: http://localhost:18081/admin/ ; bootstrap user healthos-local-admin. Read the local .secrets/keycloak_admin file privately on your machine; do not paste its value into chat, commit, shell history or logs. The bootstrap administrator is created on initial startup only. After establishing a reviewed admin account, remove the temporary bootstrap account; deleting/changing the file does not change an existing account. No admin account for HealthOS runtime.

Issuer: http://localhost:18081/realms/healthos-dev
Discovery: issuer + /.well-known/openid-configuration
The management port is not published. Dev HTTP and start-dev must never be used for staging/production. Current issuer is browser-local; do not disable issuer validation to make a container connect. A future OIDC client must use a consistent canonical issuer and reviewed backchannel routing. No client or authenticated API smoke test is included yet.

Verification note (2026-12-13): Keycloak database ownership/plane separation, realm import, exact host-side discovery issuer/JWKS URI, and public signing keys passed after adding the project-scoped `identity_access` bridge network (`healthos_identity_access` for this Compose project). The active mapping is loopback-only at `127.0.0.1:18081`; PostgreSQL and Kafka remain on internal networks. The same two public signing keys remained after a Keycloak-only container recreation. See [Build 00 verification checkpoint](../engineering/build-00.md) for details and remaining OIDC flow checks.

Use make idp-stop to stop Keycloak without deleting its database. Review docker compose --profile identity logs keycloak privately. Verify image digest, actual nonroot UID and permissions, database role login and memory use; run a real OIDC authorization-code/PKCE flow with an approved test client during the next identity design work. Realm persistence and host discovery/JWKS are verified; browser admin-console access and login success have not.

Before staging: production-like TLS/host/proxy policy, reviewed admin and MFA configuration, signing/key rotation and revocation checks, audit, backup/restore and security scan/SBOM. See ADR 0008.
