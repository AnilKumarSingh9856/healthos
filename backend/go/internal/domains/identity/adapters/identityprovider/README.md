# Identity provider adapter

**Status:** Planned — README-only

## Responsibility
Integrate the reviewed identity solution.

## What belongs here
Provider implementation, verifier adapter and tests; no vendor chosen.

## Design pattern
Adapter to established protocols and maintained libraries.

## Boundary rules
Keycloak excluded; no custom cryptography or OAuth/OIDC protocol implementation. No code before ADR.

## Completion evidence
Issuer/audience/signature/expiry, revocation, recovery and threat-model tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
