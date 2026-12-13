# Universal Identity

**Status:** Planned — README-only

## Responsibility
Stable person identity and account lifecycle; integration with an approved identity solution.

## What belongs here
Permanent internal IDs, issuer/subject mapping and personal sessions.

## Design pattern
Pragmatic DDD and hexagonal architecture; domain/application/adapters are ownership boundaries, not separate runtimes.

## Boundary rules
Do not implement credentials or auth protocols before the identity ADR and Build 00 gate; no tenant memberships or patient chart merges.

## Completion evidence
Uniqueness, verified sign-in, session revocation, concurrency and negative authorization.

A README reserves a location; it does not create a Go package, runtime service, approved feature or completed test. Follow the approved private product requirements and Build 00 gates before adding implementation.
