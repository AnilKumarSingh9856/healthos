# Identity provider adapter

**Status:** CORE-01 development implementation authorized.

## Responsibility
Integrate the reviewed identity solution.

## What belongs here
Provider implementation, verifier adapter and tests; Keycloak selected by ADR 0008.

## Design pattern
Adapter to established protocols and maintained libraries.

## Boundary rules
Keycloak via reviewed OIDC libraries; no custom cryptography or OAuth/OIDC protocol implementation. Map invalid callbacks and provider/network failures to safe typed application errors at this boundary; log only sanitized stages with request correlation. Build 00 production and release gates remain open.

## Completion evidence
Issuer/audience/signature/expiry, revocation, recovery and threat-model tests.

Reconcile against approved private requirements before declaring CORE-01 complete. Keep private requirements out of public Git.
