# ADR: Native Go HTTP and identity-provider selection
Status: owner decision, implementation in progress.

Use net/http and ServeMux, standard-library middleware, context and slog. Chi and Keycloak are excluded from new implementation. Preserve modular monolith boundaries. Docker-first, PostgreSQL and Kafka remain the direction.

Removing Keycloak does not authorize homemade authentication or cryptography. Select a maintained identity solution or approved Go-based identity implementation using reviewed standards and libraries in a separate ADR. Resolve credential lifecycle, MFA, token validation, revocation, recovery, and threat model before CORE-01. No identity endpoints are authorized by this scaffold.

The source language minimum is Go 1.23.2 for compatibility; the proposed Docker build toolchain is 1.27.5 (official Go release). Production/support policy requires a supported patched toolchain. Verify image tag/digest and actual container build before staging.
