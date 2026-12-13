# Security tests

**Status:** CORE-01 security verification in progress.

## Responsibility
Verify trust boundaries and adversarial failures.

## What belongs here
OIDC state/nonce/PKCE negative cases, authentication, CSRF, session ownership/revocation and redaction tests. Tenant isolation is outside CORE-01.

## Design pattern
Negative and abuse-case testing.

## Boundary rules
Use synthetic data; never bypass runtime policy for convenience.

## Completion evidence
Denied access, missing context and no secret leakage.

Tests use synthetic data only. Build 00 production and release gates remain open.
