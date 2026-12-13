# Identity provider adapter

**Status:** Planned — README-only

## Responsibility
Integrate the reviewed identity solution.

## What belongs here
Provider implementation, verifier adapter and tests; Keycloak selected by ADR 0008.

## Design pattern
Adapter to established protocols and maintained libraries.

## Boundary rules
Keycloak via reviewed OIDC libraries; no custom cryptography or OAuth/OIDC protocol implementation. No product code before Build 00 and client/session design gates.

## Completion evidence
Issuer/audience/signature/expiry, revocation, recovery and threat-model tests.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
