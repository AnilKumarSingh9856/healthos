# Keycloak development infrastructure

**Status:** Configured in source; runtime verification pending.

Own the local identity-provider container entry point, separate database provisioning and realm import. Keycloak handles credentials and authentication; Go owns product identity and healthcare authorization. Official JVM image 26.8.2, Compose identity profile, loopback HTTP only. Bootstrap secrets are generated locally and passed to the process environment, not committed. Docker access remains privileged.

Use the [local Keycloak runbook](../../docs/runbooks/local-keycloak.md). Do not add live users, real patient information, production settings, client secrets, Java extensions or wildcard redirect URIs. The realm is synthetic and only initialized on first import; changes do not overwrite existing realm data. Production TLS, hostname/proxy trust, HA, backups, admin access, security review and OIDC client design remain separate gates.
