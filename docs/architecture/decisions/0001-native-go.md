# ADR: Native Go HTTP and identity-provider selection
Status: partially superseded by [0007-pragmatic-go-libraries.md](0007-pragmatic-go-libraries.md) for routing and logging. Identity-provider exclusion is superseded by [ADR 0008](0008-keycloak.md); no custom auth remains in effect.

Use net/http and ServeMux, standard-library middleware, context and slog. Chi and Keycloak are excluded from new implementation. Preserve modular monolith boundaries. Docker-first, PostgreSQL and Kafka remain the direction.

Removing Keycloak does not authorize homemade authentication or cryptography. Select a maintained identity solution or approved Go-based identity implementation using reviewed standards and libraries in a separate ADR. Resolve credential lifecycle, MFA, token validation, revocation, recovery, and threat model before CORE-01. No identity endpoints are authorized by this scaffold.

Historical source-language minimum was Go 1.23.2. Current go.mod and Dockerfile target Go 1.27.5. Production/support policy requires a supported patched toolchain. Verify image tag/digest and actual container build before staging.
